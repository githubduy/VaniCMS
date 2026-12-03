// Package theme is the Theme Engine: built-in themes (embedded) overridden by data/themes/<id>/,
// owner customisation (accent colour, font, logo) and the site layout every public page is rendered in.
// Files: theme.go (registry, assets), render.go (layout, Markdown), admin.go (appearance page).
package theme

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Info is a theme's theme.json.
type Info struct {
	ID          string    `json:"-"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Accent      string    `json:"accent"`
	Font        string    `json:"font"`
	Preview     [2]string `json:"preview"`
}

// Fonts are system font stacks: no web-font download keeps pages fast.
var Fonts = map[string]string{
	"system":  `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`,
	"serif":   `Georgia, "Times New Roman", serif`,
	"rounded": `ui-rounded, "SF Pro Rounded", "Segoe UI", system-ui, sans-serif`,
}

var (
	idRe     = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	fileRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,39}$`)
	colourRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	assets   = map[string]bool{"theme.css": true, "mobile.css": true, "desktop.css": true}
)

// MenuNode is one entry of a menu as a visitor sees it: a label, an address and the entries below it.
type MenuNode struct {
	Label    string
	URL      string
	Children []MenuNode
}

// Engine renders public pages in the active theme.
type Engine struct {
	DB      *sql.DB
	DataDir string
	Nav     func() []sdk.Link                                     // public navigation from plugins
	Menu    func(ctx context.Context, position string) []MenuNode // the header and footer menus
	Scripts func() []string                                       // scripts plugins add to every public page
}

// open reads a theme file, preferring data/themes/<id>/ over the built-in copy.
func (e *Engine) open(id, file string) ([]byte, error) {
	if !idRe.MatchString(id) || !fileRe.MatchString(file) {
		return nil, fs.ErrNotExist
	}
	if b, err := os.ReadFile(filepath.Join(e.DataDir, "themes", id, file)); err == nil { // #nosec G304 -- id and file match idRe and fileRe, no separator or ".."
		return b, nil
	}
	return fs.ReadFile(web.Themes, id+"/"+file)
}

// List returns all themes (built-in and installed), sorted by name.
func (e *Engine) List() []Info {
	ids := map[string]bool{}
	if ents, err := fs.ReadDir(web.Themes, "."); err == nil {
		for _, d := range ents {
			ids[d.Name()] = true
		}
	}
	if ents, err := os.ReadDir(filepath.Join(e.DataDir, "themes")); err == nil {
		for _, d := range ents {
			if d.IsDir() {
				ids[d.Name()] = true
			}
		}
	}
	var out []Info
	for id := range ids {
		if in, ok := e.Info(id); ok {
			out = append(out, in)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Info loads one theme's metadata.
func (e *Engine) Info(id string) (Info, bool) {
	b, err := e.open(id, "theme.json")
	if err != nil {
		return Info{}, false
	}
	var in Info
	if json.Unmarshal(b, &in) != nil {
		return Info{}, false
	}
	in.ID = id
	return in, true
}

// Active returns the chosen theme id (falls back to market).
func (e *Engine) Active(r *http.Request) string {
	id := settings.Get(r.Context(), e.DB, "core", "theme", "market")
	if _, ok := e.Info(id); !ok {
		return "market"
	}
	return id
}

// OverrideDir returns the folder of the active theme in the data folder, where the theme may replace plugin templates.
// It returns "" for a built-in theme.
func (e *Engine) OverrideDir(r *http.Request) string {
	id := e.Active(r)
	if !idRe.MatchString(id) {
		return ""
	}
	dir := filepath.Join(e.DataDir, "themes", id)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}

// Register serves /theme/{id}/{file} and the appearance admin page.
func (e *Engine) Register(m *http.ServeMux) {
	m.HandleFunc("GET /theme/{id}/{file}", func(w http.ResponseWriter, r *http.Request) {
		file := r.PathValue("file")
		if !assets[file] {
			http.NotFound(w, r)
			return
		}
		b, err := e.open(r.PathValue("id"), file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(b) // #nosec G705 -- static CSS served as text/css with nosniff; file name is on the assets whitelist
	})
	m.HandleFunc("GET /favicon.ico", e.favicon)
	m.HandleFunc("GET /admin/appearance", e.appearance)
	m.HandleFunc("POST /admin/appearance", e.appearance)
}
