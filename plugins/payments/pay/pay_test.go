package pay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func hmacSHA256(key, msg string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestStripeSignature(t *testing.T) {
	body := []byte(`{"type":"checkout.session.completed"}`)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	sign := func(ts int64, b []byte) string {
		mac := hmacSHA256(secret, fmt.Sprintf("%d.%s", ts, b))
		return fmt.Sprintf("t=%d,v1=%s", ts, mac)
	}
	if !validStripeSignature(body, sign(now.Unix(), body), secret, now) {
		t.Fatal("a correct signature was refused")
	}
	if validStripeSignature([]byte(`{"type":"x"}`), sign(now.Unix(), body), secret, now) {
		t.Fatal("a changed body was accepted")
	}
	if validStripeSignature(body, sign(now.Unix()-600, body), secret, now) {
		t.Fatal("an event older than five minutes was accepted")
	}
	if validStripeSignature(body, sign(now.Unix(), body), "whsec_other", now) {
		t.Fatal("a signature from another secret was accepted")
	}
	if validStripeSignature(body, "", secret, now) {
		t.Fatal("a missing header was accepted")
	}
}

func TestPayAmount(t *testing.T) {
	cases := []struct {
		minor    int64
		decimals int
		want     string
	}{{199000, 0, "199000"}, {123456, 2, "1234.56"}, {5, 2, "0.05"}, {1000, 2, "10.00"}}
	for _, c := range cases {
		if got := payAmount(c.minor, c.decimals); got != c.want {
			t.Errorf("payAmount(%d, %d) = %q, want %q", c.minor, c.decimals, got, c.want)
		}
	}
}

// A method is ready only with its key, and PayPal only in the currencies it takes.
func TestReadyMethods(t *testing.T) {
	if got := (Config{}).Ready(); len(got) != 0 {
		t.Fatalf("no keys, ready = %v", got)
	}
	if got := (Config{StripeKey: "pk_test_1"}).Ready(); len(got) != 0 {
		t.Fatal("a publishable key is not enough to take cards")
	}
	card := Config{StripeKey: "sk_test_1"}
	if !card.usable("card", "VND") || card.usable("paypal", "USD") {
		t.Fatal("a Stripe key should make cards usable in any currency, and nothing else")
	}
	pp := Config{PayPalID: "id", PayPalSecret: "s"}
	if !pp.usable("paypal", "USD") {
		t.Fatal("PayPal with credentials should take USD")
	}
	if pp.usable("paypal", "VND") {
		t.Fatal("PayPal must not take a currency outside its list")
	}
	if (Config{PayPalID: "id"}).usable("paypal", "USD") {
		t.Fatal("PayPal without its secret is not ready")
	}
}

// The PayPal token call sends the app credentials as Basic auth and asks for client_credentials.
func TestPayPalTokenRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if r.URL.Path != "/v1/oauth2/token" || !ok || user != "client" || pass != "secret" {
			http.Error(w, "bad", http.StatusUnauthorized)
			return
		}
		if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "client_credentials" {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"access_token":"A21_token"}`)
	}))
	defer srv.Close()
	old := paypalAPIs["sandbox"]
	paypalAPIs["sandbox"] = srv.URL
	t.Cleanup(func() { paypalAPIs["sandbox"] = old })

	tok, err := paypalToken(context.Background(), Config{PayPalID: "client", PayPalSecret: "secret"})
	if err != nil || tok != "A21_token" {
		t.Fatalf("token = %q, err = %v", tok, err)
	}
}

// A provider error is reported by status only: the body may hold details the payer must not see.
func TestProviderErrorHidesBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "secret detail", http.StatusUnauthorized)
	}))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	err := payCall(req, &struct{}{})
	if err == nil || err.Error() != "provider answered 401" {
		t.Fatalf("err = %v", err)
	}
}

func TestRequestCheck(t *testing.T) {
	ok := requestData{Owner: "shop", Ref: "ABC", Token: "0123456789abcdef", Method: "card", Amount: 1000, Currency: "USD", ReturnPath: "/shop/order/ABC?t=x"}
	if why := ok.check(); why != "" {
		t.Fatalf("a valid request was refused: %s", why)
	}
	bad := map[string]func(r *requestData){
		"short token":    func(r *requestData) { r.Token = "abc" },
		"unknown method": func(r *requestData) { r.Method = "bank" },
		"no amount":      func(r *requestData) { r.Amount = 0 },
		"open redirect":  func(r *requestData) { r.ReturnPath = "//evil.example/x" },
		"no currency":    func(r *requestData) { r.Currency = "" },
	}
	for name, mutate := range bad {
		r := ok
		mutate(&r)
		if r.check() == "" {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A request repeated for the same record is recorded once, so a module may send it again after a restart.
func TestRequestedOnce(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(Migrations["001_charges.sql"]); err != nil {
		t.Fatal(err)
	}
	svc := &Service{DB: db}
	payload, _ := json.Marshal(requestData{Owner: "shop", Ref: "ABC", Token: "0123456789abcdef", Method: "card",
		Amount: 199000, Decimals: 0, Currency: "VND", Description: "Order ABC", ReturnPath: "/shop/order/ABC?t=x"})
	for range 2 {
		if _, err := svc.requested(payload); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM payments_charges WHERE owner = 'shop' AND owner_ref = 'ABC'`).Scan(&n)
	if n != 1 {
		t.Fatalf("charges = %d, want 1", n)
	}
}
