package sdk

import (
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestThemeFileRefusesBadNames(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "plugins", "shop"), 0o750)
	_ = os.WriteFile(filepath.Join(dir, "plugins", "shop", "a.html"), []byte("ok"), 0o600)
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set(HeaderThemeDir, base64.RawURLEncoding.EncodeToString([]byte(dir)))
	if b, ok := ThemeFile(r, "shop", "a.html"); !ok || string(b) != "ok" {
		t.Fatal("valid file not read")
	}
	for _, c := range [][2]string{{"..", "a.html"}, {"shop", "../a.html"}, {"shop/x", "a.html"}, {"shop", "a.txt"}} {
		if _, ok := ThemeFile(r, c[0], c[1]); ok {
			t.Errorf("%v accepted", c)
		}
	}
	r.Header.Set(HeaderThemeDir, base64.RawURLEncoding.EncodeToString([]byte("relative/dir")))
	if _, ok := ThemeFile(r, "shop", "a.html"); ok {
		t.Error("relative dir accepted")
	}
}
