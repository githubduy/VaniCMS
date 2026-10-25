// The site icon. Browsers ask for /favicon.ico on their own, so the address always answers: with the icon the owner chose
// in the appearance page, or with the built-in icon until one is chosen.
package theme

import (
	_ "embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/vanicms/vanicms/core/features/settings"
)

// defaultFavicon is the icon every site has until the owner chooses another.
//
//go:embed favicon.svg
var defaultFavicon []byte

// favicon serves the site icon: a copy of a photo in the uploads folder when the owner chose one, otherwise the built-in
// icon.
func (e *Engine) favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	rel := strings.TrimPrefix(settings.Get(r.Context(), e.DB, "core", "favicon", ""), "/")
	if strings.HasPrefix(rel, "uploads/") && !strings.Contains(rel, "..") {
		if b, err := os.ReadFile(filepath.Join(e.DataDir, filepath.FromSlash(rel))); err == nil {
			w.Header().Set("Content-Type", http.DetectContentType(b))
			_, _ = w.Write(b)
			return
		}
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = w.Write(defaultFavicon)
}
