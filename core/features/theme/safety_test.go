package theme

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenRefusesBadNames(t *testing.T) {
	e := &Engine{DataDir: t.TempDir()}
	for _, c := range [][2]string{{"..", "theme.json"}, {"../x", "theme.css"}, {"market", "../theme.css"}, {"market", "a/b"}, {"Market", "theme.css"}, {"", "theme.css"}} {
		if _, err := e.open(c[0], c[1]); err == nil {
			t.Errorf("%v accepted", c)
		}
	}
}

func TestAssetHeaders(t *testing.T) {
	e := &Engine{DataDir: t.TempDir()}
	mux := http.NewServeMux()
	e.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/theme/market/theme.css", nil))
	if rec.Code != 200 || rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/theme/market/theme.json", nil))
	if rec.Code != 404 {
		t.Fatalf("non-asset served: %d", rec.Code)
	}
}
