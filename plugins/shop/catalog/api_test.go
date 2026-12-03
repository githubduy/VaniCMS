package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// allScopes is what a token holds in the tests that need every route.
const allScopes = "catalog:read,stock:read,stock:write,orders:read,orders:write"

// newAPIShop opens an empty shop database the way the plugin has it: the core tables the shop reads, the shop migrations,
// and one connection, as sdk.OpenDB gives.
func newAPIShop(t *testing.T) *Shop {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "shop.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE settings (owner TEXT NOT NULL DEFAULT 'core', key TEXT NOT NULL, value TEXT NOT NULL,
		PRIMARY KEY (owner, key));
		CREATE TABLE media (id INTEGER PRIMARY KEY, path TEXT NOT NULL DEFAULT '', variants TEXT NOT NULL DEFAULT '{}', width INTEGER NOT NULL DEFAULT 0, height INTEGER NOT NULL DEFAULT 0, deleted_at TEXT);
		CREATE TABLE media_usage (media_id INTEGER NOT NULL, owner TEXT NOT NULL, entity_id INTEGER NOT NULL);
		CREATE TABLE audit_log (id INTEGER PRIMARY KEY, user_id INTEGER, action TEXT NOT NULL, entity TEXT NOT NULL,
		entity_id INTEGER, detail TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT (datetime('now')))`); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(Migrations))
	for name := range Migrations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, err := db.Exec(Migrations[name]); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return &Shop{DB: db}
}

// eventLog records the events the shop sends to the core, through a socket that stands in for it.
type eventLog struct {
	mu  sync.Mutex
	got []string // "name key"
}

func (e *eventLog) count(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, g := range e.got {
		if strings.HasPrefix(g, name+" ") {
			n++
		}
	}
	return n
}

func (e *eventLog) keys(name string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, g := range e.got {
		if k, ok := strings.CutPrefix(g, name+" "); ok {
			out = append(out, k)
		}
	}
	return out
}

func captureEvents(t *testing.T) *eventLog {
	t.Helper()
	log := &eventLog{}
	sock := filepath.Join(t.TempDir(), "events.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ev struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		log.mu.Lock()
		log.got = append(log.got, ev.Name+" "+ev.ID)
		log.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	t.Setenv(sdk.EnvCallback, sock)
	t.Setenv(sdk.EnvToken, "test-token")
	return log
}

// seedProduct saves a published product. stock nil means the product does not track stock.
func seedProduct(t *testing.T, s *Shop, name string, price int64, stock *int64, opts ...Option) int64 {
	t.Helper()
	id, err := s.Save(context.Background(), 0, Input{Name: name, Status: "published", Price: price, Stock: stock, Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func variantIDs(t *testing.T, s *Shop, productID int64) []int64 {
	t.Helper()
	rows, err := s.DB.Query(`SELECT id FROM shop_variants WHERE product_id = ? ORDER BY id`, productID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// variantStock reads the stock a variant has now, as the shop counts it; ok is false when it is not tracked.
func variantStock(t *testing.T, s *Shop, variantID int64) (int64, bool) {
	t.Helper()
	var n sql.NullInt64
	if err := s.DB.QueryRow(`SELECT `+ownStock+` FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.id = ?`, variantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n.Int64, n.Valid
}

func ordersCount(t *testing.T, s *Shop) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM shop_orders`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// apiMux serves the API the way the plugin registers it: every route behind its scope.
func apiMux(s *Shop) *http.ServeMux {
	mux := http.NewServeMux()
	for _, rt := range s.apiRoutes() {
		mux.HandleFunc(rt.Pattern, sdk.RequireScope(rt.Scope, rt.Handler))
	}
	return mux
}

// call sends a request with the scopes and token the core passes, and the Idempotency-Key when key is not empty.
func call(mux http.Handler, method, target, body, scopes, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(sdk.HeaderAPIScopes, scopes)
	req.Header.Set(sdk.HeaderAPIToken, "tok_1")
	if key != "" {
		req.Header.Set(headerIdempotencyKey, key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func decodeBodyMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body is not a JSON object (%d): %s", rec.Code, rec.Body.String())
	}
	return out
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
}

// TestAPIRoutesRegistered checks that the plugin announces every API route, so the core mounts them.
func TestAPIRoutesRegistered(t *testing.T) {
	s := newAPIShop(t)
	p := sdk.New(sdk.Manifest{ID: "shop", Name: "Web Shop"})
	s.Register(p)
	have := map[string]bool{}
	for _, r := range p.Manifest().Routes {
		have[r] = true
	}
	for _, rt := range s.apiRoutes() {
		if !have[rt.Pattern] {
			t.Errorf("route %q is not registered", rt.Pattern)
		}
	}
}

// samplePath fills the path values of a route pattern with sample values.
func samplePath(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	path = strings.ReplaceAll(path, "{id}", "1")
	return strings.ReplaceAll(path, "{code}", "ABC123")
}

// TestAPIEveryRouteNeedsItsScope sends each route without its scope, and with the other scopes only. Each gets a 403
// JSON answer that names the scope the route needs, and the handler does not run.
func TestAPIEveryRouteNeedsItsScope(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	for _, rt := range s.apiRoutes() {
		var others []string
		for _, sc := range strings.Split(allScopes, ",") {
			if sc != rt.Scope {
				others = append(others, sc)
			}
		}
		method := strings.Fields(rt.Pattern)[0]
		for _, scopes := range []string{"", strings.Join(others, ",")} {
			rec := call(mux, method, samplePath(rt.Pattern), `{"stock":1}`, scopes, "k-scope")
			wantStatus(t, rec, http.StatusForbidden)
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s: body is not JSON: %s", rt.Pattern, rec.Body.String())
			}
			if body["error"] != "forbidden" || body["scope"] != rt.Scope {
				t.Errorf("%s with scopes %q: body %v, want forbidden for %s", rt.Pattern, scopes, body, rt.Scope)
			}
		}
	}
}

// seedCatalog makes the products the list tests use: five published products with distinct change times, and a draft.
func seedCatalog(t *testing.T, s *Shop) []int64 {
	t.Helper()
	var ids []int64
	for i := 1; i <= 5; i++ {
		ids = append(ids, seedProduct(t, s, fmt.Sprintf("Item %d", i), int64(i)*1000, nil))
	}
	seedProduct(t, s, "Draft", 100, nil)
	if _, err := s.DB.Exec(`UPDATE shop_products SET status = 'draft' WHERE name = 'Draft'`); err != nil {
		t.Fatal(err)
	}
	// Item n changed on 2026-01-0n, so the order of the pages is clear.
	for i, id := range ids {
		if _, err := s.DB.Exec(`UPDATE shop_products SET updated_at = ? WHERE id = ?`, fmt.Sprintf("2026-01-0%d 10:00:00", i+1), id); err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

func TestAPIProductsPagination(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	ids := seedCatalog(t, s)

	var seen []float64
	cursor := ""
	pages := 0
	for {
		target := "/api/v1/products?limit=2"
		if cursor != "" {
			target += "&cursor=" + cursor
		}
		rec := call(mux, http.MethodGet, target, "", allScopes, "")
		wantStatus(t, rec, http.StatusOK)
		body := decodeBodyMap(t, rec)
		data := body["data"].([]any)
		if len(data) > 2 {
			t.Fatalf("page of %d rows, limit is 2", len(data))
		}
		for _, item := range data {
			p := item.(map[string]any)
			seen = append(seen, p["id"].(float64))
			price := p["price"].(map[string]any)
			if price["currency"] != "VND" {
				t.Fatalf("price has currency %v, want the store currency VND", price["currency"])
			}
		}
		pages++
		next, _ := body["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
		if pages > 5 {
			t.Fatal("paging does not end")
		}
	}
	if pages != 3 {
		t.Fatalf("got %d pages, want 3", pages)
	}
	want := []float64{float64(ids[0]), float64(ids[1]), float64(ids[2]), float64(ids[3]), float64(ids[4])}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("paged ids %v, want %v (oldest change first, the draft left out)", seen, want)
	}

	// The limit is at most 100, and a bad one is refused with the field named.
	rec := call(mux, http.MethodGet, "/api/v1/products?limit=500", "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	if got := len(decodeBodyMap(t, rec)["data"].([]any)); got != 5 {
		t.Fatalf("limit=500 gave %d rows, want all 5", got)
	}
	for _, bad := range []string{"limit=0", "limit=abc", "cursor=!!!", "updated_since=yesterday"} {
		rec := call(mux, http.MethodGet, "/api/v1/products?"+bad, "", allScopes, "")
		wantStatus(t, rec, http.StatusUnprocessableEntity)
		if fields, _ := decodeBodyMap(t, rec)["fields"].(map[string]any); len(fields) != 1 {
			t.Fatalf("%s: fields %v", bad, fields)
		}
	}

	// updated_since keeps the rows changed at or after the time.
	rec = call(mux, http.MethodGet, "/api/v1/products?updated_since=2026-01-03T10:00:00Z", "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	data := decodeBodyMap(t, rec)["data"].([]any)
	if len(data) != 3 || data[0].(map[string]any)["id"].(float64) != float64(ids[2]) {
		t.Fatalf("updated_since gave %d rows starting at %v, want items 3 to 5", len(data), data)
	}
}

func TestAPIProductDetail(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	stock := int64(4)
	id := seedProduct(t, s, "Cap", 150000, &stock)
	draft := seedProduct(t, s, "Secret", 1, nil)
	if _, err := s.DB.Exec(`UPDATE shop_products SET status = 'draft' WHERE id = ?`, draft); err != nil {
		t.Fatal(err)
	}

	rec := call(mux, http.MethodGet, fmt.Sprintf("/api/v1/products/%d", id), "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	body := decodeBodyMap(t, rec)
	if body["name"] != "Cap" {
		t.Fatalf("name %v", body["name"])
	}
	if p := body["price"].(map[string]any); p["amount"].(float64) != 150000 || p["currency"] != "VND" {
		t.Fatalf("price %v", p)
	}
	variants := body["variants"].([]any)
	if len(variants) != 1 || variants[0].(map[string]any)["stock"].(float64) != 4 {
		t.Fatalf("variants %v, want one with stock 4", variants)
	}
	for _, path := range []string{fmt.Sprintf("/api/v1/products/%d", draft), "/api/v1/products/999", "/api/v1/products/x"} {
		wantStatus(t, call(mux, http.MethodGet, path, "", allScopes, ""), http.StatusNotFound)
	}
}

func TestAPIStockFeed(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	ten := int64(10)
	seedProduct(t, s, "Plain", 1000, &ten)
	grouped := seedProduct(t, s, "Shirt", 2000, nil, Option{Name: "Size", Values: []string{"S", "M"}})
	vs := variantIDs(t, s, grouped)
	if _, err := s.DB.Exec(`UPDATE shop_variants SET stock_override = 4 WHERE id = ?`, vs[0]); err != nil {
		t.Fatal(err)
	}

	rec := call(mux, http.MethodGet, "/api/v1/stock", "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	data := decodeBodyMap(t, rec)["data"].([]any)
	if len(data) != 3 {
		t.Fatalf("got %d variants, want 3", len(data))
	}
	stocks := map[string]any{}
	for _, item := range data {
		row := item.(map[string]any)
		stocks[row["label"].(string)] = row["stock"]
	}
	if stocks[""] != float64(10) || stocks["S"] != float64(4) || stocks["M"] != nil {
		t.Fatalf("stock %v, want 10, 4 and null (not tracked)", stocks)
	}

	// Pages of one row each, to the end.
	seen := 0
	cursor := ""
	for i := 0; i < 10; i++ {
		target := "/api/v1/stock?limit=1"
		if cursor != "" {
			target += "&cursor=" + cursor
		}
		body := decodeBodyMap(t, call(mux, http.MethodGet, target, "", allScopes, ""))
		seen += len(body["data"].([]any))
		next, _ := body["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	if seen != 3 {
		t.Fatalf("paged %d variants, want 3", seen)
	}
}

func TestAPIVariantStock(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	five := int64(5)
	simple := seedProduct(t, s, "Mug", 1000, &five)
	sv := variantIDs(t, s, simple)[0]
	grouped := seedProduct(t, s, "Tee", 2000, nil, Option{Name: "Size", Values: []string{"S", "M"}})
	gv := variantIDs(t, s, grouped)
	if _, err := s.DB.Exec(`UPDATE shop_variants SET stock_override = 2 WHERE id = ?`, gv[0]); err != nil {
		t.Fatal(err)
	}
	path := func(id int64) string { return fmt.Sprintf("/api/v1/variants/%d/stock", id) }

	// The key is required.
	rec := call(mux, http.MethodPatch, path(sv), `{"stock":7}`, allScopes, "")
	wantStatus(t, rec, http.StatusBadRequest)
	if got := decodeBodyMap(t, rec)["error"]; got != "idempotency_key_required" {
		t.Fatalf("no key: error %v", got)
	}

	// An absolute count.
	rec = call(mux, http.MethodPatch, path(sv), `{"stock":7}`, allScopes, "stock-1")
	wantStatus(t, rec, http.StatusOK)
	first := rec.Body.String()
	if got := decodeBodyMap(t, rec)["stock"]; got != float64(7) {
		t.Fatalf("stock %v, want 7", got)
	}
	if n, _ := variantStock(t, s, sv); n != 7 {
		t.Fatalf("stored stock %d, want 7", n)
	}

	// The same key and body: the same answer again, and no second change.
	rec = call(mux, http.MethodPatch, path(sv), `{"stock":7}`, allScopes, "stock-1")
	wantStatus(t, rec, http.StatusOK)
	if rec.Body.String() != first || rec.Header().Get(headerReplayed) != "true" {
		t.Fatalf("replay gave %q (replayed %q), want the first answer %q", rec.Body.String(), rec.Header().Get(headerReplayed), first)
	}

	// A delta of the same key and another body is refused.
	rec = call(mux, http.MethodPatch, path(sv), `{"delta":-1}`, allScopes, "stock-1")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	if n, _ := variantStock(t, s, sv); n != 7 {
		t.Fatalf("a refused request changed stock to %d", n)
	}

	// A delta moves the count; a delta below zero is refused and changes nothing.
	wantStatus(t, call(mux, http.MethodPatch, path(sv), `{"delta":-3}`, allScopes, "stock-2"), http.StatusOK)
	if n, _ := variantStock(t, s, sv); n != 4 {
		t.Fatalf("stock %d after delta -3, want 4", n)
	}
	rec = call(mux, http.MethodPatch, path(sv), `{"delta":-10}`, allScopes, "stock-3")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	if got := decodeBodyMap(t, rec)["error"]; got != "stock_below_zero" {
		t.Fatalf("error %v", got)
	}

	// Bad bodies: both or neither of stock and delta, an unknown field, a negative count.
	wantStatus(t, call(mux, http.MethodPatch, path(sv), `{"stock":1,"delta":1}`, allScopes, "stock-4"), http.StatusUnprocessableEntity)
	wantStatus(t, call(mux, http.MethodPatch, path(sv), `{"stok":1}`, allScopes, "stock-5"), http.StatusBadRequest)
	wantStatus(t, call(mux, http.MethodPatch, path(sv), `{"stock":-1}`, allScopes, "stock-6"), http.StatusUnprocessableEntity)

	// A variant with its own count, and a product without stock tracking.
	wantStatus(t, call(mux, http.MethodPatch, path(gv[0]), `{"stock":9}`, allScopes, "stock-7"), http.StatusOK)
	if n, _ := variantStock(t, s, gv[0]); n != 9 {
		t.Fatalf("own count %d, want 9", n)
	}
	rec = call(mux, http.MethodPatch, path(gv[1]), `{"delta":1}`, allScopes, "stock-8")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	if got := decodeBodyMap(t, rec)["error"]; got != "not_tracked" {
		t.Fatalf("error %v, want not_tracked", got)
	}
	wantStatus(t, call(mux, http.MethodPatch, "/api/v1/variants/9999/stock", `{"stock":1}`, allScopes, "stock-9"), http.StatusNotFound)

	// A change of stock moves the variant in the stock feed.
	// updated_since counts whole seconds, so wait a second: every change above is then older than the time.
	time.Sleep(1100 * time.Millisecond)
	since := time.Now().UTC().Format(time.RFC3339Nano)
	wantStatus(t, call(mux, http.MethodPatch, path(gv[0]), `{"delta":-1}`, allScopes, "stock-10"), http.StatusOK)
	feed := decodeBodyMap(t, call(mux, http.MethodGet, "/api/v1/stock?updated_since="+since, "", allScopes, ""))["data"].([]any)
	if len(feed) != 1 || feed[0].(map[string]any)["variant_id"] != float64(gv[0]) {
		t.Fatalf("stock feed since the change: %v, want only variant %d", feed, gv[0])
	}
}

// TestAPIIdempotencyKeyIsPerToken checks that the same key from another token is a different request.
func TestAPIIdempotencyKeyIsPerToken(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	stock := int64(1)
	id := seedProduct(t, s, "Pen", 500, &stock)
	v := variantIDs(t, s, id)[0]
	path := fmt.Sprintf("/api/v1/variants/%d/stock", v)
	wantStatus(t, call(mux, http.MethodPatch, path, `{"stock":3}`, allScopes, "same"), http.StatusOK)

	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"stock":3}`))
	req.Header.Set(sdk.HeaderAPIScopes, allScopes)
	req.Header.Set(sdk.HeaderAPIToken, "tok_2")
	req.Header.Set(headerIdempotencyKey, "same")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusOK)
	if rec.Header().Get(headerReplayed) != "" {
		t.Fatal("another token got the answer kept for the first one")
	}
}

// TestAPIIdempotencyKeyExpires checks that a key is kept for 24 hours and then may be used again.
func TestAPIIdempotencyKeyExpires(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	stock := int64(10)
	id := seedProduct(t, s, "Lamp", 9000, &stock)
	v := variantIDs(t, s, id)[0]
	path := fmt.Sprintf("/api/v1/variants/%d/stock", v)

	realNow := apiNow
	t.Cleanup(func() { apiNow = realNow })
	start := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	apiNow = func() time.Time { return start }
	wantStatus(t, call(mux, http.MethodPatch, path, `{"delta":-1}`, allScopes, "exp"), http.StatusOK)

	apiNow = func() time.Time { return start.Add(23*time.Hour + 59*time.Minute) }
	rec := call(mux, http.MethodPatch, path, `{"delta":-1}`, allScopes, "exp")
	wantStatus(t, rec, http.StatusOK)
	if rec.Header().Get(headerReplayed) != "true" {
		t.Fatal("a key 23h59m old should still be replayed")
	}

	apiNow = func() time.Time { return start.Add(24 * time.Hour) }
	rec = call(mux, http.MethodPatch, path, `{"delta":-1}`, allScopes, "exp")
	wantStatus(t, rec, http.StatusOK)
	if rec.Header().Get(headerReplayed) != "" {
		t.Fatal("a key 24h old should be used again")
	}
	if n, _ := variantStock(t, s, v); n != 8 {
		t.Fatalf("stock %d, want 8 (the first call, then the call after the key expired)", n)
	}
}

func TestAPIOrdersAndOnlineCheckoutShareStock(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	events := captureEvents(t)
	ctx := context.Background()
	ten := int64(10)
	hat := seedProduct(t, s, "Hat", 100000, &ten)
	v := variantIDs(t, s, hat)[0]
	scarce := int64(3)
	seedProduct(t, s, "Scarce", 5000, &scarce)

	orderBody := `{"name":"Lan","phone":"0905 123 456","address":"12 Le Loi, Hue","payment":"cod","lines":[{"variant_id":` + fmt.Sprint(v) + `,"qty":2}]}`
	since := time.Now().UTC().Format(time.RFC3339Nano)

	// Validation: every bad field is named, and nothing is written.
	rec := call(mux, http.MethodPost, "/api/v1/orders", `{"name":"","phone":"12","payment":"card","lines":[{"variant_id":0,"qty":0}]}`, allScopes, "bad-1")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	fields := decodeBodyMap(t, rec)["fields"].(map[string]any)
	for _, f := range []string{"name", "phone", "address", "payment", "lines[0].variant_id", "lines[0].qty"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("field %s not named in %v", f, fields)
		}
	}
	wantStatus(t, call(mux, http.MethodPost, "/api/v1/orders", `{"nmae":"x"}`, allScopes, "bad-2"), http.StatusBadRequest)
	if n := ordersCount(t, s); n != 0 {
		t.Fatalf("refused requests wrote %d orders", n)
	}

	// The API order: 201, stock taken, order.created announced once.
	rec = call(mux, http.MethodPost, "/api/v1/orders", orderBody, allScopes, "order-1")
	wantStatus(t, rec, http.StatusCreated)
	first := rec.Body.String()
	order := decodeBodyMap(t, rec)
	code := order["code"].(string)
	if total := order["total"].(map[string]any); total["amount"] != float64(200000) || total["currency"] != "VND" {
		t.Fatalf("total %v, want 200000 VND", total)
	}
	if order["status"] != "new" || order["paid_at"] != nil {
		t.Fatalf("status %v, paid_at %v", order["status"], order["paid_at"])
	}
	if n, _ := variantStock(t, s, v); n != 8 {
		t.Fatalf("stock %d after the API order, want 8", n)
	}
	if got := events.keys("order.created"); len(got) != 1 || got[0] != "order:"+code {
		t.Fatalf("events %v, want one order.created for %s", got, code)
	}

	// The same key and body: the same 201 again, with no second order and no second event.
	rec = call(mux, http.MethodPost, "/api/v1/orders", orderBody, allScopes, "order-1")
	wantStatus(t, rec, http.StatusCreated)
	if rec.Body.String() != first || rec.Header().Get(headerReplayed) != "true" {
		t.Fatalf("replay did not return the first answer")
	}
	if n := ordersCount(t, s); n != 1 {
		t.Fatalf("replay made %d orders in all", n)
	}
	if events.count("order.created") != 1 {
		t.Fatal("replay announced the order again")
	}

	// The same key with another body is refused, and the first order is untouched.
	rec = call(mux, http.MethodPost, "/api/v1/orders", strings.Replace(orderBody, `"qty":2`, `"qty":3`, 1), allScopes, "order-1")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	if got := decodeBodyMap(t, rec)["error"]; got != "idempotency_key_reused" {
		t.Fatalf("error %v", got)
	}

	// Out of stock is 409, takes nothing, and the refusal is kept for its key.
	big := strings.Replace(orderBody, `"qty":2`, `"qty":9`, 1)
	rec = call(mux, http.MethodPost, "/api/v1/orders", big, allScopes, "order-2")
	wantStatus(t, rec, http.StatusConflict)
	if got := decodeBodyMap(t, rec)["error"]; got != "out_of_stock" {
		t.Fatalf("error %v", got)
	}
	if n, _ := variantStock(t, s, v); n != 8 {
		t.Fatalf("a refused order changed stock to %d", n)
	}
	rec = call(mux, http.MethodPost, "/api/v1/orders", big, allScopes, "order-2")
	wantStatus(t, rec, http.StatusConflict)
	if rec.Header().Get(headerReplayed) != "true" {
		t.Fatal("the 409 should be kept for its key")
	}

	// The online checkout of the same variant takes from the same stock and announces the same event.
	cart := "cart-online"
	if _, err := s.DB.Exec(`INSERT INTO shop_carts (token_hash) VALUES (?)`, cart); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO shop_cart_items (cart, variant_id, qty) VALUES (?, ?, 3)`, cart, v); err != nil {
		t.Fatal(err)
	}
	online, err := s.placeOrder(ctx, cart, Order{Name: "Minh", Phone: "0911222333", Address: "Da Nang", Payment: "cod", Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := variantStock(t, s, v); n != 5 {
		t.Fatalf("stock %d after both orders, want 5 (10 - 2 - 3)", n)
	}
	if got := events.keys("order.created"); len(got) != 2 || got[1] != "order:"+online.Code {
		t.Fatalf("events %v, want the online order second", got)
	}

	// The API lists both orders, oldest change first, with their lines and no private fields.
	rec = call(mux, http.MethodGet, "/api/v1/orders?limit=1", "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	body := decodeBodyMap(t, rec)
	if len(body["data"].([]any)) != 1 || body["next_cursor"] == nil {
		t.Fatalf("first page %v", body)
	}
	rec = call(mux, http.MethodGet, "/api/v1/orders?limit=1&cursor="+body["next_cursor"].(string), "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	body = decodeBodyMap(t, rec)
	data := body["data"].([]any)
	if len(data) != 1 || body["next_cursor"] != nil || data[0].(map[string]any)["code"] != online.Code {
		t.Fatalf("second page %v", body)
	}
	rec = call(mux, http.MethodGet, "/api/v1/orders/"+code, "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "view_token") || strings.Contains(rec.Body.String(), "staff_note") {
		t.Fatal("private fields are in the API answer")
	}
	if lines := decodeBodyMap(t, rec)["lines"].([]any); len(lines) != 1 || lines[0].(map[string]any)["qty"] != float64(2) {
		t.Fatalf("lines %v", lines)
	}
	wantStatus(t, call(mux, http.MethodGet, "/api/v1/orders/NOPE", "", allScopes, ""), http.StatusNotFound)

	// Both sales moved the variant in the stock feed, after the time we started from.
	rec = call(mux, http.MethodGet, "/api/v1/stock?updated_since="+since, "", allScopes, "")
	wantStatus(t, rec, http.StatusOK)
	found := false
	for _, item := range decodeBodyMap(t, rec)["data"].([]any) {
		row := item.(map[string]any)
		if row["variant_id"] == float64(v) {
			found = true
			if row["stock"] != float64(5) {
				t.Fatalf("stock feed says %v, want 5", row["stock"])
			}
		}
	}
	if !found {
		t.Fatal("the stock feed does not show the variant that sold")
	}
}

func TestAPIIdempotencyKeyFromAnotherRouteIsRefused(t *testing.T) {
	s := newAPIShop(t)
	mux := apiMux(s)
	stock := int64(5)
	id := seedProduct(t, s, "Bag", 3000, &stock)
	v := variantIDs(t, s, id)[0]
	wantStatus(t, call(mux, http.MethodPatch, fmt.Sprintf("/api/v1/variants/%d/stock", v), `{"stock":6}`, allScopes, "shared"), http.StatusOK)
	rec := call(mux, http.MethodPost, "/api/v1/orders", `{"stock":6}`, allScopes, "shared")
	wantStatus(t, rec, http.StatusUnprocessableEntity)
	if got := decodeBodyMap(t, rec)["error"]; got != "idempotency_key_reused" {
		t.Fatalf("error %v", got)
	}
}
