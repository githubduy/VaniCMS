package webhooks

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vanicms/vanicms/sdk"

	_ "modernc.org/sqlite"
)

// testKey is a fixed module key for the tests.
var testKey = bytes.Repeat([]byte{9}, 32)

// newTestService opens an empty site database with the module's migrations. The clock is the returned time; a test moves
// it forward by assigning to it.
func newTestService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for name, text := range Migrations {
		if _, err := db.Exec(text); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	svc := &Service{DB: db, Key: testKey, wake: make(chan struct{}, 1)}
	svc.clock = func() time.Time { return now }
	return svc, &now
}

// addTestEndpoint stores an address for the given events and returns its id and secret.
func addTestEndpoint(t *testing.T, svc *Service, address string, events ...string) (int64, string) {
	t.Helper()
	secret, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	id, err := svc.addEndpoint(context.Background(), address, events, secret)
	if err != nil {
		t.Fatal(err)
	}
	return id, secret
}

// count runs a COUNT query with the given arguments.
func count(t *testing.T, svc *Service, query string, args ...any) int {
	t.Helper()
	var n int
	if err := svc.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// delivery is what a test reads back from a queued row.
type deliveryRow struct {
	deliveryID, status, nextAt, lastError string
	attempts, lastCode                    int
}

func rowOf(t *testing.T, svc *Service) deliveryRow {
	t.Helper()
	var d deliveryRow
	err := svc.DB.QueryRow(`SELECT delivery_id, status, attempts, last_code, last_error, next_at FROM webhooks_deliveries ORDER BY id DESC LIMIT 1`).
		Scan(&d.deliveryID, &d.status, &d.attempts, &d.lastCode, &d.lastError, &d.nextAt)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// hit is one request the test address received.
type hit struct {
	header http.Header
	body   []byte
}

// recorder is a test address. code gives the status of the nth request, counted from 1.
type recorder struct {
	mu   sync.Mutex
	hits []hit
	code func(n int) int
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rc.mu.Lock()
	rc.hits = append(rc.hits, hit{header: r.Header.Clone(), body: body})
	n := len(rc.hits)
	rc.mu.Unlock()
	w.WriteHeader(rc.code(n))
}

func (rc *recorder) all() []hit {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return append([]hit(nil), rc.hits...)
}

func (rc *recorder) count() int { return len(rc.all()) }

func always(status int) func(int) int { return func(int) int { return status } }

// mount registers the admin routes on a mux, as the core does through the plugin.
func mount(svc *Service) *http.ServeMux {
	mux := http.NewServeMux()
	for _, rt := range svc.routes() {
		mux.HandleFunc(rt.pattern, rt.h)
	}
	return mux
}

// adminRequest sends a request as a signed-in user with the given role. A form is posted as urlencoded.
func adminRequest(mux http.Handler, method, target string, form url.Values, role string) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if role != "" {
		req.Header.Set(sdk.HeaderUser, "1")
		req.Header.Set(sdk.HeaderRole, role)
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}
