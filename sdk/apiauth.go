package sdk

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

// Headers the core sets on API requests after it has checked the Bearer token. The core drops any value of these
// headers that the client sent, so a plugin may trust them once the request reached it.
const (
	HeaderAPIScopes = "X-Vani-Api-Scopes" // comma-separated scopes of the token, e.g. "catalog:read,stock:read"
	HeaderAPIToken  = "X-Vani-Api-Token"  // id of the API token that made the request
)

// Scopes of the shop API. A token holds some of them; each route needs exactly the one it names.
const (
	ScopeCatalogRead = "catalog:read"
	ScopeStockRead   = "stock:read"
	ScopeStockWrite  = "stock:write"
	ScopeOrdersRead  = "orders:read"
	ScopeOrdersWrite = "orders:write"
)

// APIScopes returns the scopes the core passed for this request. Blank entries are skipped.
func APIScopes(r *http.Request) []string {
	var out []string
	for _, s := range strings.Split(r.Header.Get(HeaderAPIScopes), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// HasScope reports whether the request carries the scope.
func HasScope(r *http.Request, scope string) bool {
	return slices.Contains(APIScopes(r), scope)
}

// APIToken returns the id of the API token that made the request, or "" when the request carries none.
func APIToken(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get(HeaderAPIToken))
}

// RequireScope serves h only when the request carries scope. Otherwise it answers 403 with a JSON body that names the
// scope the route needed: {"error":"forbidden","scope":"..."}.
func RequireScope(scope string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !HasScope(r, scope) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "forbidden", "scope": scope})
			return
		}
		h(w, r)
	}
}
