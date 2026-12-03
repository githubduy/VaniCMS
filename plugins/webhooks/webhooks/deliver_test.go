package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignatureMatchesHMAC(t *testing.T) {
	body := []byte(`{"id":"x"}`)
	mac := hmac.New(sha256.New, []byte("whsec_secret"))
	mac.Write([]byte("1700000000." + string(body)))
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got := Signature("whsec_secret", "1700000000", body); got != want {
		t.Fatalf("Signature = %s, want %s", got, want)
	}
	if Signature("whsec_other", "1700000000", body) == want {
		t.Fatal("another secret gave the same signature")
	}
	if Signature("whsec_secret", "1700000001", body) == want {
		t.Fatal("another timestamp gave the same signature")
	}
	if Signature("whsec_secret", "1700000000", []byte(`{"id":"y"}`)) == want {
		t.Fatal("a changed body gave the same signature")
	}
}

func TestDeliverySignedWithHeaders(t *testing.T) {
	svc, clock := newTestService(t)
	rec := &recorder{code: always(http.StatusOK)}
	srv := httptest.NewTLSServer(rec)
	t.Cleanup(srv.Close)
	svc.Client = srv.Client()
	_, secret := addTestEndpoint(t, svc, srv.URL, "order.created")

	if err := svc.Enqueue(context.Background(), "order.created", json.RawMessage(`{"code":"A1","total":1000}`)); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.RunDue(context.Background()); err != nil || n != 1 {
		t.Fatalf("RunDue = %d, %v; want 1 try", n, err)
	}
	hits := rec.all()
	if len(hits) != 1 {
		t.Fatalf("address got %d requests, want 1", len(hits))
	}
	h, body := hits[0].header, hits[0].body
	row := rowOf(t, svc)
	if row.status != "delivered" || row.attempts != 1 || row.lastCode != 200 {
		t.Fatalf("row = %+v, want delivered after one try with 200", row)
	}
	if got := h.Get("X-Vani-Event"); got != "order.created" {
		t.Fatalf("X-Vani-Event = %q", got)
	}
	if got := h.Get("X-Vani-Delivery"); got != row.deliveryID || got == "" {
		t.Fatalf("X-Vani-Delivery = %q, want the stored id %q", got, row.deliveryID)
	}
	ts := h.Get("X-Vani-Timestamp")
	if ts != strconv.FormatInt(clock.Unix(), 10) {
		t.Fatalf("X-Vani-Timestamp = %q, want %d", ts, clock.Unix())
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	if want := "sha256=" + hex.EncodeToString(mac.Sum(nil)); h.Get("X-Vani-Signature") != want {
		t.Fatalf("X-Vani-Signature = %q, want %q", h.Get("X-Vani-Signature"), want)
	}
	if h.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", h.Get("Content-Type"))
	}
	var env struct {
		ID    string         `json:"id"`
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if env.ID != row.deliveryID || env.Event != "order.created" || env.Data["code"] != "A1" {
		t.Fatalf("envelope = %+v", env)
	}
}

func TestRetryAfterServerError(t *testing.T) {
	svc, clock := newTestService(t)
	rec := &recorder{code: func(n int) int {
		if n < 3 {
			return http.StatusInternalServerError
		}
		return http.StatusOK
	}}
	srv := httptest.NewTLSServer(rec)
	t.Cleanup(srv.Close)
	svc.Client = srv.Client()
	addTestEndpoint(t, svc, srv.URL, "payment.paid")
	ctx := context.Background()
	if err := svc.Enqueue(ctx, "payment.paid", json.RawMessage(`{"owner":"shop","ref":"A1","provider_ref":"cs_1"}`)); err != nil {
		t.Fatal(err)
	}
	start := *clock

	svc.RunDue(ctx)
	row := rowOf(t, svc)
	if row.status != "pending" || row.attempts != 1 || row.lastCode != 500 {
		t.Fatalf("after first try row = %+v", row)
	}
	if row.nextAt != stamp(start.Add(30*time.Second)) {
		t.Fatalf("next try at %s, want 30 s after the first", row.nextAt)
	}

	*clock = start.Add(29 * time.Second)
	svc.RunDue(ctx)
	if rec.count() != 1 {
		t.Fatalf("retried after 29 s: %d requests", rec.count())
	}

	*clock = start.Add(30 * time.Second)
	svc.RunDue(ctx)
	if rec.count() != 2 {
		t.Fatalf("requests = %d, want 2 after the first wait", rec.count())
	}
	if got := rowOf(t, svc).nextAt; got != stamp(start.Add(90*time.Second)) {
		t.Fatalf("second wait ends at %s, want 60 s later again", got)
	}

	*clock = start.Add(90 * time.Second)
	svc.RunDue(ctx)
	row = rowOf(t, svc)
	if row.status != "delivered" || row.attempts != 3 {
		t.Fatalf("final row = %+v, want delivered on try 3", row)
	}
	ids := map[string]bool{}
	for _, h := range rec.all() {
		ids[h.header.Get("X-Vani-Delivery")] = true
	}
	if len(ids) != 1 || !ids[row.deliveryID] {
		t.Fatalf("delivery ids across tries = %v, want the one id %s", ids, row.deliveryID)
	}
}

func TestStopsAfterMaxTries(t *testing.T) {
	svc, clock := newTestService(t)
	rec := &recorder{code: always(http.StatusInternalServerError)}
	srv := httptest.NewTLSServer(rec)
	t.Cleanup(srv.Close)
	svc.Client = srv.Client()
	addTestEndpoint(t, svc, srv.URL, "stock.low")
	ctx := context.Background()
	if err := svc.Enqueue(ctx, "stock.low", json.RawMessage(`{"product":"Mug","stock":2,"id":7}`)); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		svc.RunDue(ctx)
		*clock = clock.Add(24 * time.Hour)
	}
	want := 1 + maxRetries
	if rec.count() != want {
		t.Fatalf("requests = %d, want %d (the first try and %d retries)", rec.count(), want, maxRetries)
	}
	row := rowOf(t, svc)
	if row.status != "failed" || row.attempts != want {
		t.Fatalf("row = %+v, want failed after %d tries", row, want)
	}
}

func TestBackoffGrowsAndStops(t *testing.T) {
	prev := time.Duration(0)
	for n := 1; n <= maxRetries; n++ {
		d := backoff(n)
		if d <= prev {
			t.Fatalf("backoff(%d) = %s, not longer than %s", n, d, prev)
		}
		prev = d
	}
	if backoff(maxRetries+5) != backoff(maxRetries) {
		t.Fatal("the wait stops growing after the last retry")
	}
}

// hangingServer answers only when the test ends or the request is cancelled.
func hangingServer(t *testing.T) (*httptest.Server, *recorder) {
	t.Helper()
	release := make(chan struct{})
	rec := &recorder{code: always(http.StatusOK)}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.ServeHTTP(httptest.NewRecorder(), r)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv, rec
}

func TestHungAddressTimesOut(t *testing.T) {
	old := requestTimeout
	requestTimeout = 200 * time.Millisecond
	t.Cleanup(func() { requestTimeout = old })

	svc, _ := newTestService(t)
	srv, _ := hangingServer(t)
	svc.Client = srv.Client()
	addTestEndpoint(t, svc, srv.URL, "order.created")
	if err := svc.Enqueue(context.Background(), "order.created", json.RawMessage(`{"code":"H1"}`)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	svc.RunDue(context.Background())
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("a hung address held the pass for %s", elapsed)
	}
	row := rowOf(t, svc)
	if row.status != "pending" || row.attempts != 1 || row.lastError == "" {
		t.Fatalf("row = %+v, want a failed try waiting for a retry", row)
	}
}

func TestQueueingDoesNotWaitForAddress(t *testing.T) {
	svc, _ := newTestService(t)
	srv, rec := hangingServer(t)
	svc.Client = srv.Client()
	addTestEndpoint(t, svc, srv.URL, "order.created")

	hook := svc.hook("order.created")
	start := time.Now()
	if _, err := hook(json.RawMessage(`{"code":"Q1"}`)); err != nil {
		t.Fatalf("hook failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("the hook took %s; it must only queue", elapsed)
	}
	if rec.count() != 0 {
		t.Fatal("the hook sent a request itself")
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_deliveries WHERE status = 'pending'`); n != 1 {
		t.Fatalf("queued = %d, want 1", n)
	}
}

func TestPrivateAddressIsBlocked(t *testing.T) {
	svc, _ := newTestService(t)
	rec := &recorder{code: always(http.StatusOK)}
	srv := httptest.NewTLSServer(rec) // 127.0.0.1: this machine
	t.Cleanup(srv.Close)
	// svc.Client stays nil: the guarded client is the one under test.
	addTestEndpoint(t, svc, srv.URL, "order.created")
	if err := svc.Enqueue(context.Background(), "order.created", json.RawMessage(`{"code":"P1"}`)); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(context.Background())
	if rec.count() != 0 {
		t.Fatalf("a loopback address received %d requests", rec.count())
	}
	row := rowOf(t, svc)
	if row.status != "pending" || !strings.Contains(row.lastError, errPrivateURL.Error()) {
		t.Fatalf("row = %+v, want the private address refused", row)
	}
}

func TestSameEventQueuedAndSentOnce(t *testing.T) {
	svc, _ := newTestService(t)
	rec := &recorder{code: always(http.StatusOK)}
	srv := httptest.NewTLSServer(rec)
	t.Cleanup(srv.Close)
	svc.Client = srv.Client()
	addTestEndpoint(t, svc, srv.URL, "order.created")
	ctx := context.Background()
	payload := json.RawMessage(`{"code":"D1","total":500}`)

	for range 2 {
		if err := svc.Enqueue(ctx, "order.created", payload); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_deliveries`); n != 1 {
		t.Fatalf("rows = %d, want the repeated event queued once", n)
	}
	svc.RunDue(ctx)
	if err := svc.Enqueue(ctx, "order.created", payload); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(ctx)
	if rec.count() != 1 {
		t.Fatalf("requests = %d, want 1: a delivered event is not sent again", rec.count())
	}
	if err := svc.Enqueue(ctx, "order.created", json.RawMessage(`{"code":"D2"}`)); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(ctx)
	if rec.count() != 2 {
		t.Fatalf("a new order was not sent: %d requests", rec.count())
	}
}

func TestOnlySubscribedEventsAndActiveAddresses(t *testing.T) {
	svc, _ := newTestService(t)
	rec := &recorder{code: always(http.StatusOK)}
	srv := httptest.NewTLSServer(rec)
	t.Cleanup(srv.Close)
	svc.Client = srv.Client()
	id, _ := addTestEndpoint(t, svc, srv.URL, "stock.low")
	ctx := context.Background()

	if err := svc.Enqueue(ctx, "order.created", json.RawMessage(`{"code":"S1"}`)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_deliveries`); n != 0 {
		t.Fatalf("an unsubscribed event was queued: %d rows", n)
	}

	if err := svc.Enqueue(ctx, "stock.low", json.RawMessage(`{"product":"Cup","stock":1,"id":3}`)); err != nil {
		t.Fatal(err)
	}
	if err := svc.toggleEndpoint(ctx, id); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(ctx)
	if rec.count() != 0 {
		t.Fatal("a switched-off address received an event")
	}
	if err := svc.toggleEndpoint(ctx, id); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(ctx)
	if rec.count() != 1 {
		t.Fatalf("after switching on, requests = %d, want 1", rec.count())
	}
}

func TestBadPayloadIsNotQueued(t *testing.T) {
	svc, _ := newTestService(t)
	addTestEndpoint(t, svc, "https://example.com/hook", "order.created")
	hook := svc.hook("order.created")
	if _, err := hook(json.RawMessage(`{bad`)); err != nil {
		t.Fatalf("a bad payload must not make the core retry: %v", err)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_deliveries`); n != 0 {
		t.Fatalf("rows = %d, want none", n)
	}
}

func TestPruneKeepsPendingDeliveries(t *testing.T) {
	svc, clock := newTestService(t)
	addTestEndpoint(t, svc, "https://example.com/hook", "order.created")
	ctx := context.Background()
	if err := svc.Enqueue(ctx, "order.created", json.RawMessage(`{"code":"K1"}`)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Enqueue(ctx, "order.created", json.RawMessage(`{"code":"K2"}`)); err != nil {
		t.Fatal(err)
	}
	old := stamp(clock.Add(-31 * 24 * time.Hour))
	if _, err := svc.DB.Exec(`UPDATE webhooks_deliveries SET status = 'delivered', created_at = ? WHERE event_key = 'order:K1'`, old); err != nil {
		t.Fatal(err)
	}
	if err := svc.prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, svc, `SELECT COUNT(*) FROM webhooks_deliveries`); n != 1 {
		t.Fatalf("rows after prune = %d, want only the pending one", n)
	}
}
