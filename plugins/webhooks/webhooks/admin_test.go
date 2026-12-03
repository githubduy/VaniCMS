package webhooks

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/vanicms/vanicms/sdk"
)

var shownSecret = regexp.MustCompile(`whsec_[0-9a-f]{64}`)

func TestAdminNeedsSettingsCapability(t *testing.T) {
	svc, _ := newTestService(t)
	mux := mount(svc)
	if rr := adminRequest(mux, http.MethodGet, "/admin/webhooks", nil, ""); rr.Code != http.StatusForbidden {
		t.Fatalf("anonymous = %d, want 403", rr.Code)
	}
	if rr := adminRequest(mux, http.MethodGet, "/admin/webhooks", nil, sdk.RoleEditor); rr.Code != http.StatusForbidden {
		t.Fatalf("editor = %d, want 403", rr.Code)
	}
	if rr := adminRequest(mux, http.MethodGet, "/admin/webhooks", nil, sdk.RoleAdmin); rr.Code != http.StatusOK {
		t.Fatalf("admin = %d, want 200", rr.Code)
	}
	form := url.Values{"url": {"https://example.com/hook"}, "event": {"order.created"}}
	if rr := adminRequest(mux, http.MethodPost, "/admin/webhooks", form, sdk.RoleEditor); rr.Code != http.StatusForbidden {
		t.Fatalf("editor create = %d, want 403", rr.Code)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_endpoints`); n != 0 {
		t.Fatalf("a refused request stored %d addresses", n)
	}
}

func TestCreateShowsSecretOnceAndStoresItSealed(t *testing.T) {
	svc, _ := newTestService(t)
	mux := mount(svc)
	form := url.Values{"url": {"https://example.com/hook"}, "event": {"order.created", "stock.low"}}
	rr := adminRequest(mux, http.MethodPost, "/admin/webhooks", form, sdk.RoleAdmin)
	if rr.Code != http.StatusOK {
		t.Fatalf("create = %d", rr.Code)
	}
	if rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the page with a secret may be cached")
	}
	secrets := shownSecret.FindAllString(rr.Body.String(), -1)
	if len(secrets) != 1 {
		t.Fatalf("secrets on the page = %d, want 1", len(secrets))
	}
	var sealed, events string
	if err := svc.DB.QueryRow(`SELECT secret, events FROM webhooks_endpoints`).Scan(&sealed, &events); err != nil {
		t.Fatal(err)
	}
	if events != "order.created,stock.low" {
		t.Fatalf("events = %q", events)
	}
	if sealed == secrets[0] {
		t.Fatal("the secret is stored in plain text")
	}
	plain, err := open(testKey, sealed)
	if err != nil || plain != secrets[0] {
		t.Fatalf("stored secret does not open to the shown one: %v", err)
	}

	list := adminRequest(mux, http.MethodGet, "/admin/webhooks", nil, sdk.RoleAdmin)
	if strings.Contains(list.Body.String(), "whsec_") {
		t.Fatal("the secret is shown again after it was shown once")
	}
	if !strings.Contains(list.Body.String(), "https://example.com/hook") {
		t.Fatal("the new address is not listed")
	}
}

func TestCreateRefusesBadAddressesAndNoEvent(t *testing.T) {
	svc, _ := newTestService(t)
	mux := mount(svc)
	cases := []struct {
		name string
		form url.Values
		want string
	}{
		{"plain http", url.Values{"url": {"http://example.com/hook"}, "event": {"order.created"}}, "https://"},
		{"loopback", url.Values{"url": {"https://127.0.0.1/hook"}, "event": {"order.created"}}, "points to this machine"},
		{"private network", url.Values{"url": {"https://10.1.2.3/hook"}, "event": {"order.created"}}, "private network"},
		{"no event", url.Values{"url": {"https://example.com/hook"}}, "at least one event"},
	}
	for _, c := range cases {
		rr := adminRequest(mux, http.MethodPost, "/admin/webhooks", c.form, sdk.RoleAdmin)
		if rr.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", c.name, rr.Code)
		}
		if !strings.Contains(rr.Body.String(), c.want) {
			t.Errorf("%s: page does not explain the refusal (want %q)", c.name, c.want)
		}
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_endpoints`); n != 0 {
		t.Fatalf("refused addresses were stored: %d", n)
	}
}

func TestToggleAndDelete(t *testing.T) {
	svc, _ := newTestService(t)
	mux := mount(svc)
	id, _ := addTestEndpoint(t, svc, "https://example.com/hook", "order.created")
	base := "/admin/webhooks/" + strconv.FormatInt(id, 10)

	rr := adminRequest(mux, http.MethodPost, base+"/toggle", url.Values{}, sdk.RoleAdmin)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("toggle = %d, want 303", rr.Code)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_endpoints WHERE active = 0`); n != 1 {
		t.Fatal("the address is not switched off")
	}
	rr = adminRequest(mux, http.MethodPost, base+"/delete", url.Values{}, sdk.RoleAdmin)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rr.Code)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_endpoints`); n != 0 {
		t.Fatal("the address was not deleted")
	}
	if rr := adminRequest(mux, http.MethodPost, base+"/toggle", url.Values{}, sdk.RoleAdmin); rr.Code != http.StatusNotFound {
		t.Fatalf("toggle of a deleted address = %d, want 404", rr.Code)
	}
	if rr := adminRequest(mux, http.MethodGet, "/admin/webhooks/abc", nil, sdk.RoleAdmin); rr.Code != http.StatusNotFound {
		t.Fatalf("bad id = %d, want 404", rr.Code)
	}
}

func TestDetailsShowLastTwentyDeliveries(t *testing.T) {
	svc, clock := newTestService(t)
	mux := mount(svc)
	id, _ := addTestEndpoint(t, svc, "https://example.com/hook", "order.created")
	for i := range 25 {
		_, err := svc.DB.Exec(`INSERT INTO webhooks_deliveries (endpoint_id, event, event_key, delivery_id, body, status, attempts, next_at, created_at)
			VALUES (?, 'order.created', ?, ?, '{}', 'delivered', 1, ?, ?)`,
			id, "order:"+strconv.Itoa(i), "dlv-"+strconv.Itoa(100+i), stamp(*clock), stamp(*clock))
		if err != nil {
			t.Fatal(err)
		}
	}
	rr := adminRequest(mux, http.MethodGet, "/admin/webhooks/"+strconv.FormatInt(id, 10), nil, sdk.RoleAdmin)
	if rr.Code != http.StatusOK {
		t.Fatalf("details = %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "dlv-124") || !strings.Contains(body, "dlv-105") {
		t.Fatal("the newest twenty deliveries are not all shown")
	}
	if strings.Contains(body, "dlv-104") {
		t.Fatal("more than twenty deliveries are shown")
	}
}
