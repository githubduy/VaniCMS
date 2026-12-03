package pay

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"
)

// paypalFake plays PayPal's token, verify-signature and capture endpoints. A signature is good only when it is "good"
// and the webhook id matches; every call is counted.
type paypalFake struct {
	verifies, captures atomic.Int32
}

func (f *paypalFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v1/oauth2/token":
		fmt.Fprint(w, `{"access_token":"tok"}`)
	case r.URL.Path == "/v1/notifications/verify-webhook-signature":
		f.verifies.Add(1)
		var in struct {
			WebhookID string `json:"webhook_id"`
			Sig       string `json:"transmission_sig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		status := "FAILURE"
		if in.WebhookID == "WH-1" && in.Sig == "good" {
			status = "SUCCESS"
		}
		fmt.Fprintf(w, `{"verification_status":%q}`, status)
	case r.URL.Path == "/v2/checkout/orders/ORDER1/capture":
		f.captures.Add(1)
		fmt.Fprint(w, `{"status":"COMPLETED"}`)
	default:
		http.NotFound(w, r)
	}
}

// testKey is a fixed module key for the tests.
var testKey = bytes.Repeat([]byte{7}, 32)

// paypalWebhookDB holds one open PayPal charge already sent to PayPal as order ORDER1, with the payment announcement
// marked done so the test does not need the core's event channel.
func paypalWebhookDB(t *testing.T) (*Service, string) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE settings (owner TEXT NOT NULL DEFAULT 'core', key TEXT NOT NULL, value TEXT NOT NULL,
		PRIMARY KEY (owner, key))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(Migrations["001_charges.sql"]); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := SaveConfig(ctx, db, testKey, Config{PayPalID: "client", PayPalSecret: "secret", PayPalHook: "WH-1"}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{DB: db, Key: testKey}
	payload, _ := json.Marshal(requestData{Owner: "shop", Ref: "ABC", Token: "0123456789abcdef", Method: "paypal",
		Amount: 1000, Decimals: 2, Currency: "USD", Description: "Order ABC", ReturnPath: "/shop/order/ABC?t=x"})
	if _, err := svc.requested(payload); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.QueryRow(`SELECT id FROM payments_charges`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE payments_charges SET provider_ref = 'ORDER1', announced = 1 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	return svc, id
}

func useFakePayPal(t *testing.T) *paypalFake {
	t.Helper()
	fake := &paypalFake{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	old := paypalAPIs["sandbox"]
	paypalAPIs["sandbox"] = srv.URL
	t.Cleanup(func() { paypalAPIs["sandbox"] = old })
	return fake
}

func postPayPalEvent(t *testing.T, svc *Service, body string, sig string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/pay/paypal/webhook", strings.NewReader(body))
	req.Header.Set("PAYPAL-AUTH-ALGO", "SHA256withRSA")
	req.Header.Set("PAYPAL-CERT-URL", "https://api.sandbox.paypal.com/cert.pem")
	req.Header.Set("PAYPAL-TRANSMISSION-ID", "t-1")
	req.Header.Set("PAYPAL-TRANSMISSION-SIG", sig)
	req.Header.Set("PAYPAL-TRANSMISSION-TIME", "2026-12-03T00:00:00Z")
	rec := httptest.NewRecorder()
	svc.paypalWebhook(rec, req)
	return rec
}

func chargeStatus(t *testing.T, svc *Service, id string) string {
	t.Helper()
	var status string
	if err := svc.DB.QueryRow(`SELECT status FROM payments_charges WHERE id = ?`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

// An approved order is captured by the webhook and the charge is marked paid, even if the payer never came back.
func TestPayPalApprovedOrderIsCaptured(t *testing.T) {
	fake := useFakePayPal(t)
	svc, id := paypalWebhookDB(t)
	body := fmt.Sprintf(`{"event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"ORDER1",
		"purchase_units":[{"custom_id":%q}]}}`, id)

	rec := postPayPalEvent(t, svc, body, "good")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fake.verifies.Load() != 1 || fake.captures.Load() != 1 {
		t.Fatalf("verify calls = %d, capture calls = %d; want 1 and 1", fake.verifies.Load(), fake.captures.Load())
	}
	if got := chargeStatus(t, svc, id); got != "paid" {
		t.Fatalf("charge status = %q, want paid", got)
	}
}

// A signature PayPal does not confirm is refused before anything is read or captured.
func TestPayPalBadSignatureRefused(t *testing.T) {
	fake := useFakePayPal(t)
	svc, id := paypalWebhookDB(t)
	body := fmt.Sprintf(`{"event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"ORDER1",
		"purchase_units":[{"custom_id":%q}]}}`, id)

	rec := postPayPalEvent(t, svc, body, "forged")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if fake.captures.Load() != 0 {
		t.Fatal("a forged event captured an order")
	}
	if got := chargeStatus(t, svc, id); got != "open" {
		t.Fatalf("charge status = %q, want open", got)
	}
}

// A completed capture only records the payment; the webhook does not capture again.
func TestPayPalCaptureCompletedOnlyRecords(t *testing.T) {
	fake := useFakePayPal(t)
	svc, id := paypalWebhookDB(t)
	body := fmt.Sprintf(`{"event_type":"PAYMENT.CAPTURE.COMPLETED","resource":{"id":"CAP1","custom_id":%q,
		"supplementary_data":{"related_ids":{"order_id":"ORDER1"}}}}`, id)

	rec := postPayPalEvent(t, svc, body, "good")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fake.captures.Load() != 0 {
		t.Fatalf("capture calls = %d, want 0", fake.captures.Load())
	}
	if got := chargeStatus(t, svc, id); got != "paid" {
		t.Fatalf("charge status = %q, want paid", got)
	}
}
