package apitokens

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanicms/vanicms/core/migrations"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := sqlitex.Migrate(db, "core", migrations.FS, "."); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestHashIsSHA256Hex(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" // sha256("abc")
	if got := Hash("abc"); got != want {
		t.Fatalf("Hash(abc) = %s, want %s", got, want)
	}
}

func TestCreateStoresOnlyTheHash(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	token, id, err := Create(ctx, db, "Till", []string{ScopeStockRead, ScopeOrdersWrite})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, "vani_") || len(token) != len("vani_")+43 {
		t.Fatalf("token %q does not have the expected shape", token)
	}
	var byHash, byToken int
	_ = db.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash = ?`, Hash(token)).Scan(&byHash)
	_ = db.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash = ?`, token).Scan(&byToken)
	if byHash != 1 || byToken != 0 {
		t.Fatalf("hash rows %d, raw token rows %d; want 1 and 0", byHash, byToken)
	}
	var scopes string
	if err := db.QueryRow(`SELECT scopes FROM api_tokens WHERE id = ?`, id).Scan(&scopes); err != nil {
		t.Fatal(err)
	}
	if scopes != "stock:read,orders:write" {
		t.Fatalf("scopes = %q", scopes)
	}
	other, _, err := Create(ctx, db, "Other", []string{ScopeCatalogRead})
	if err != nil || other == token {
		t.Fatalf("second token equal to the first or failed: %v", err)
	}
}

func TestCreateRejectsUnknownScope(t *testing.T) {
	db := openDB(t)
	if _, _, err := Create(context.Background(), db, "Bad", []string{"admin:all"}); err != ErrUnknownScope {
		t.Fatalf("err = %v, want ErrUnknownScope", err)
	}
}

func TestValidScope(t *testing.T) {
	for _, s := range []string{ScopeCatalogRead, ScopeStockRead, ScopeStockWrite, ScopeOrdersRead, ScopeOrdersWrite} {
		if !ValidScope(s) {
			t.Errorf("%s should be valid", s)
		}
	}
	for _, s := range []string{"", "stock", "stock:read ", "STOCK:READ"} {
		if ValidScope(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestBearer(t *testing.T) {
	cases := map[string]string{
		"Bearer vani_abc":     "vani_abc",
		"bearer   vani_abc  ": "vani_abc",
		"Basic vani_abc":      "",
		"vani_abc":            "",
		"":                    "",
	}
	for header, want := range cases {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		if got := bearer(r); got != want {
			t.Errorf("bearer(%q) = %q, want %q", header, got, want)
		}
	}
}

// reached records what the gate passed on: whether the request got through, its grant and its headers.
type reached struct {
	passed   bool
	grant    Grant
	hasGrant bool
	headers  http.Header
}

func gateWith(db *sql.DB, rec *reached) http.Handler {
	return Require(db, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.passed = true
		rec.grant, rec.hasGrant = GrantFrom(r.Context())
		rec.headers = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
}

func call(h http.Handler, token string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/echo", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRequireRejectsWithoutAValidToken(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	token, id, err := Create(ctx, db, "Old", []string{ScopeStockRead})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = datetime('now') WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"no token":      "",
		"unknown token": "vani_not-a-real-token",
		"revoked token": token,
	}
	for name, tok := range cases {
		var rec reached
		w := call(gateWith(db, &rec), tok, nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, w.Code)
		}
		if got := w.Body.String(); got != `{"error":"unauthorized"}` {
			t.Errorf("%s: body %q", name, got)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: content type %q", name, ct)
		}
		if rec.passed {
			t.Errorf("%s: the request reached the plugin", name)
		}
	}
}

func TestRequirePassesTheGrantAndDropsGuestHeaders(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	token, id, err := Create(ctx, db, "Till", []string{ScopeStockRead, ScopeOrdersRead})
	if err != nil {
		t.Fatal(err)
	}
	var rec reached
	w := call(gateWith(db, &rec), token, map[string]string{
		HeaderScopes: "orders:write,stock:write",
		HeaderID:     "99",
	})
	if w.Code != http.StatusNoContent || !rec.passed {
		t.Fatalf("status %d, reached %v", w.Code, rec.passed)
	}
	if !rec.hasGrant || rec.grant.ID != id || strings.Join(rec.grant.Scopes, ",") != "stock:read,orders:read" {
		t.Fatalf("grant = %+v (%v), want id %d with the stored scopes", rec.grant, rec.hasGrant, id)
	}
	if v := rec.headers.Get(HeaderScopes); v != "" {
		t.Fatalf("guest scope header reached the handler: %q", v)
	}
	if v := rec.headers.Get(HeaderID); v != "" {
		t.Fatalf("guest token header reached the handler: %q", v)
	}
	var used int
	if err := db.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE id = ? AND last_used_at IS NOT NULL`, id).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 1 {
		t.Fatal("last_used_at was not recorded")
	}
}

func TestGrantFromIsEmptyForOtherRequests(t *testing.T) {
	if _, ok := GrantFrom(context.Background()); ok {
		t.Fatal("a plain context has a grant")
	}
}
