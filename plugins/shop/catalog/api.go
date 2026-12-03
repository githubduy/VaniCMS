package catalog

// API v1 of the shop, for extensions such as a POS, a CRM or the desktop manager. The routes are registered in
// admin.go, each behind the scope it needs (sdk.RequireScope). Conventions for every route:
//   - A money value is {"amount": minor units, "currency": ISO code of the store (or of the order)}.
//   - A time is RFC 3339 in UTC.
//   - A list is a page ordered by (updated_at, id), at most 100 rows (limit defaults to 50). next_cursor is null on the
//     last page; pass it back as cursor for the next one. updated_since keeps the rows changed at or after that time.
//     A client syncs by storing the cursor and the time it started, and asking again later.
//   - An error is {"error": code, "message": text}. A 422 also has "fields", one message per bad field.
//   - A POST or PATCH needs an Idempotency-Key (see idempotency.go).

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// apiRoute is one route of the API: its pattern, the scope it needs and its handler.
type apiRoute struct {
	Pattern string
	Scope   string
	Handler http.HandlerFunc
}

// apiRoutes is the whole API. admin.go registers each route behind its scope.
func (s *Shop) apiRoutes() []apiRoute {
	return []apiRoute{
		{"GET /api/v1/products", sdk.ScopeCatalogRead, s.apiListProducts},
		{"GET /api/v1/products/{id}", sdk.ScopeCatalogRead, s.apiGetProduct},
		{"GET /api/v1/stock", sdk.ScopeStockRead, s.apiListStock},
		{"PATCH /api/v1/variants/{id}/stock", sdk.ScopeStockWrite, s.apiSetVariantStock},
		{"GET /api/v1/orders", sdk.ScopeOrdersRead, s.apiListOrders},
		{"GET /api/v1/orders/{code}", sdk.ScopeOrdersRead, s.apiGetOrder},
		{"POST /api/v1/orders", sdk.ScopeOrdersWrite, s.apiCreateOrder},
	}
}

const (
	apiDefaultLimit = 50
	apiMaxLimit     = 100
	apiBodyLimit    = 1 << 20 // bytes of a request body
)

// Money is an amount in minor units of a currency.
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func money(amount int64, currency string) Money { return Money{Amount: amount, Currency: currency} }

// apiResult is an answer: its status, its JSON body, and the work to do once the write it answers has committed.
type apiResult struct {
	Status   int
	JSON     []byte
	replayed bool   // the answer was kept from an earlier request with the same key
	after    func() // runs after the commit, e.g. to announce the event; nil for none
}

// reply is a JSON answer with the status.
func reply(status int, v any) apiResult {
	b, err := json.Marshal(v)
	if err != nil {
		return apiResult{Status: http.StatusInternalServerError, JSON: []byte(`{"error":"server_error","message":"the answer could not be encoded"}`)}
	}
	return apiResult{Status: status, JSON: b}
}

// failure is an error answer with a code the client can switch on, and a message for people.
func failure(status int, code, message string) apiResult {
	return reply(status, map[string]any{"error": code, "message": message})
}

// invalid is the 422 answer for a request whose fields are not valid.
func invalid(fields map[string]string) apiResult {
	return reply(http.StatusUnprocessableEntity, map[string]any{"error": "validation_failed", "message": "some fields are not valid", "fields": fields})
}

func notFound(what string) apiResult {
	return failure(http.StatusNotFound, "not_found", "no such "+what)
}

// apiFailed answers a database failure with 500 and logs it. The client sees no detail.
func apiFailed(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("shop: API %s %s: %v", r.Method, r.URL.Path, err)
	writeResult(w, failure(http.StatusInternalServerError, "server_error", "the request could not be completed"))
}

func writeResult(w http.ResponseWriter, res apiResult) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(res.Status)
	_, _ = w.Write(res.JSON)
}

// decodeBody reads a JSON request body. An unknown field is an error, so a misspelt field is not silently ignored.
func decodeBody(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// apiTime turns a stored time (UTC, "2006-01-02 15:04:05", with a fraction for stock) into RFC 3339.
func apiTime(stored string) string {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04:05.999999999"} {
		if t, err := time.ParseInLocation(layout, stored, time.UTC); err == nil {
			return t.Format(time.RFC3339Nano)
		}
	}
	return stored
}

// nullInt is a nullable column as a pointer, so that NULL becomes JSON null.
func nullInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

// keyed is the sort key of a row in a list: its updated_at as stored, and its id.
type keyed struct {
	at string
	id int64
}

// listParams are the query parameters of a list.
type listParams struct {
	limit  int
	since  string // updated_since in the stored form, "" for none
	cursor *keyed // the last row of the previous page; nil on the first page
}

// parseList reads limit, updated_since and cursor. The second result names the bad fields, or is nil.
func parseList(r *http.Request) (listParams, map[string]string) {
	q := r.URL.Query()
	lp := listParams{limit: apiDefaultLimit}
	bad := map[string]string{}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			bad["limit"] = "must be a whole number of at least 1"
		} else {
			lp.limit = min(n, apiMaxLimit)
		}
	}
	if v := q.Get("updated_since"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			bad["updated_since"] = "must be an RFC 3339 time"
		} else {
			lp.since = t.UTC().Format("2006-01-02 15:04:05")
		}
	}
	if v := q.Get("cursor"); v != "" {
		k, ok := decodeCursor(v)
		if !ok {
			bad["cursor"] = "is not a cursor from next_cursor"
		} else {
			lp.cursor = &k
		}
	}
	if len(bad) > 0 {
		return lp, bad
	}
	return lp, nil
}

// encodeCursor is an opaque token for a row: clients must not read it.
func encodeCursor(k keyed) string {
	return base64.RawURLEncoding.EncodeToString([]byte(k.at + "|" + strconv.FormatInt(k.id, 10)))
}

func decodeCursor(s string) (keyed, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return keyed{}, false
	}
	at, id, ok := strings.Cut(string(raw), "|")
	n, err := strconv.ParseInt(id, 10, 64)
	if !ok || err != nil || at == "" {
		return keyed{}, false
	}
	return keyed{at: at, id: n}, true
}

// pageWhere is the condition for the rows after the cursor and from updated_since, over the given columns.
func pageWhere(at, id string, lp listParams) (string, []any) {
	conds := []string{"1 = 1"}
	var args []any
	if lp.since != "" {
		conds = append(conds, at+" >= ?")
		args = append(args, lp.since)
	}
	if c := lp.cursor; c != nil {
		conds = append(conds, "("+at+" > ? OR ("+at+" = ? AND "+id+" > ?))")
		args = append(args, c.at, c.at, c.id)
	}
	return strings.Join(conds, " AND "), args
}

// sqlQuerier is what a list reads with: the pool.
type sqlQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// listPage runs one page of a list. The query must end with "LIMIT ?" and order by (updated_at, id); scan reads a row and
// its sort key. It asks for one row more than the limit, to know whether a next page exists.
func listPage[T any](ctx context.Context, db sqlQuerier, query string, args []any, limit int, scan func(*sql.Rows) (T, keyed, error)) ([]T, *string, error) {
	rows, err := db.QueryContext(ctx, query, append(args, limit+1)...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out, keys := []T{}, []keyed{}
	for rows.Next() {
		item, k, err := scan(rows)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, item)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(out) > limit {
		next := encodeCursor(keys[limit-1])
		return out[:limit], &next, nil
	}
	return out, nil, nil
}

// listJSON is the body of a list.
func listJSON(data any, next *string) map[string]any {
	return map[string]any{"data": data, "next_cursor": next}
}

// digitCount counts the digits of a phone number, so that spaces and dashes do not count.
func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}
