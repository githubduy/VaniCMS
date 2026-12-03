package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestAPIScopes(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/stock", nil)
	if got := APIScopes(r); len(got) != 0 {
		t.Fatalf("no header: got %v", got)
	}
	r.Header.Set(HeaderAPIScopes, " catalog:read, stock:read ,,orders:write ")
	want := []string{"catalog:read", "stock:read", "orders:write"}
	if got := APIScopes(r); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !HasScope(r, ScopeStockRead) || HasScope(r, ScopeStockWrite) {
		t.Fatal("HasScope disagrees with the header")
	}
}

func TestAPIToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if APIToken(r) != "" {
		t.Fatal("no token header should give an empty id")
	}
	r.Header.Set(HeaderAPIToken, " tok_42 ")
	if got := APIToken(r); got != "tok_42" {
		t.Fatalf("got %q", got)
	}
}

func TestRequireScope(t *testing.T) {
	called := false
	h := RequireScope(ScopeStockWrite, func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	// Without the scope the route is not reached, and the answer is a JSON 403 that names the scope.
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPatch, "/api/v1/variants/1/stock", nil)
	r.Header.Set(HeaderAPIScopes, "stock:read")
	h(rec, r)
	if called {
		t.Fatal("handler ran without the scope")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["error"] != "forbidden" || body["scope"] != "stock:write" {
		t.Fatalf("body %v", body)
	}

	// With the scope the handler runs and its answer is kept.
	rec = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPatch, "/api/v1/variants/1/stock", nil)
	r.Header.Set(HeaderAPIScopes, "stock:read,stock:write")
	h(rec, r)
	if !called || rec.Code != http.StatusNoContent {
		t.Fatalf("handler not run: called=%v status=%d", called, rec.Code)
	}

	// No scopes at all is refused too.
	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPatch, "/", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("no scopes: status %d", rec.Code)
	}
}
