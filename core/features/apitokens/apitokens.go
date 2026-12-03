// Package apitokens issues the tokens extensions use to call /api/v1. A token is shown once, when the owner creates
// it; the core keeps only its SHA-256 hash. Require checks the bearer token of every /api/v1 request and tells the
// plugin that serves the route which token was used and which scopes it has (see HeaderScopes and HeaderID).
package apitokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

// Scope names. A token carries any number of them; the plugin that serves a route decides which scope it needs.
const (
	ScopeCatalogRead = "catalog:read"
	ScopeStockRead   = "stock:read"
	ScopeStockWrite  = "stock:write"
	ScopeOrdersRead  = "orders:read"
	ScopeOrdersWrite = "orders:write"
)

// Scope is one choice on the token form: the scope name and the translation key of its label.
type Scope struct{ Key, Label string }

// Scopes lists every scope, in the order the form shows them.
var Scopes = []Scope{
	{ScopeCatalogRead, "apitokens.scope.catalog.read"},
	{ScopeStockRead, "apitokens.scope.stock.read"},
	{ScopeStockWrite, "apitokens.scope.stock.write"},
	{ScopeOrdersRead, "apitokens.scope.orders.read"},
	{ScopeOrdersWrite, "apitokens.scope.orders.write"},
}

// Headers the core sets on a request it forwards to a plugin for /api/v1. The core deletes whatever the caller sent
// under these names, so a plugin can trust them.
const (
	HeaderScopes = "X-Vani-Api-Scopes" // comma-separated scope names of the token
	HeaderID     = "X-Vani-Api-Token"  // id of the token (never the token itself)
)

// APIPath is the section the token gate guards.
const APIPath = "/api/v1"

// tokenPrefix makes a token easy to recognise in logs and in secret scanners.
const tokenPrefix = "vani_"

// ErrUnknownScope is returned when a scope name is not in Scopes.
var ErrUnknownScope = errors.New("apitokens: unknown scope")

// Grant is what the gate learned about a request with a valid token.
type Grant struct {
	ID     int64
	Scopes []string
}

type grantKey struct{}

// GrantFrom returns the token of a request that passed the gate. The second result is false for any other request.
func GrantFrom(ctx context.Context) (Grant, bool) {
	g, ok := ctx.Value(grantKey{}).(Grant)
	return g, ok
}

// newToken returns a fresh random token: the prefix and 32 random bytes in base64url.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// Hash is the value stored in place of a token.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ValidScope reports whether key names one of Scopes.
func ValidScope(key string) bool {
	for _, s := range Scopes {
		if s.Key == key {
			return true
		}
	}
	return false
}

// Create stores a new token with the given scopes and returns the token itself. The caller shows it once.
func Create(ctx context.Context, db *sql.DB, name string, scopes []string) (token string, id int64, err error) {
	for _, s := range scopes {
		if !ValidScope(s) {
			return "", 0, ErrUnknownScope
		}
	}
	token, err = newToken()
	if err != nil {
		return "", 0, err
	}
	res, err := db.ExecContext(ctx, `INSERT INTO api_tokens (name, token_hash, scopes) VALUES (?, ?, ?)`,
		name, Hash(token), strings.Join(scopes, ","))
	if err != nil {
		return "", 0, err
	}
	id, err = res.LastInsertId()
	return token, id, err
}

// authenticate finds the active token that matches raw and records its use. It returns false for an unknown or a
// revoked token.
func authenticate(ctx context.Context, db *sql.DB, raw string) (Grant, bool, error) {
	if !strings.HasPrefix(raw, tokenPrefix) {
		return Grant{}, false, nil
	}
	var g Grant
	var scopes string
	err := db.QueryRowContext(ctx, `SELECT id, scopes FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL`,
		Hash(raw)).Scan(&g.ID, &scopes)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, false, nil
	}
	if err != nil {
		return Grant{}, false, err
	}
	for _, s := range strings.Split(scopes, ",") {
		if ValidScope(s) {
			g.Scopes = append(g.Scopes, s)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = datetime('now') WHERE id = ?`, g.ID); err != nil {
		return Grant{}, false, err
	}
	return g, true, nil
}

// bearer returns the token of an "Authorization: Bearer" header, or "".
func bearer(r *http.Request) string {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// Require is the gate in front of /api/v1. A request without a valid, active token gets 401 with a JSON body and
// never reaches next. A valid request goes on with its Grant in the context; the plugin proxy then sets HeaderScopes
// and HeaderID from it. The session, the form token and the setup wizard do not apply here.
func Require(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Guest values never reach a plugin under these names, even if the proxy did not remove them.
		r.Header.Del(HeaderScopes)
		r.Header.Del(HeaderID)
		g, ok, err := authenticate(r.Context(), db, bearer(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, `{"error":"server_error"}`)
			return
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="vanicms"`)
			writeJSON(w, http.StatusUnauthorized, `{"error":"unauthorized"}`)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), grantKey{}, g)))
	})
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
