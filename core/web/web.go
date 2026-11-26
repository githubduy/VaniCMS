// Package web embeds the admin and setup templates, the shared CSS and the built-in themes.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/sdk"
)

//go:embed templates/*.html assets/* themes
var files embed.FS

// Themes holds the built-in themes: themes/<id>/{theme.json,theme.css,mobile.css,desktop.css}.
var Themes, _ = fs.Sub(files, "themes")

// AssetVersion is appended to CSS/JS URLs (?v=) so browsers fetch new files after an upgrade.
var AssetVersion = "dev"

// Locale returns the language of a request. The app sets it (visitor choice, then the site default).
var Locale = func(*http.Request) string { return i18n.Default }

// Format returns how the site writes dates and numbers for a request. The app sets it from the settings.
var Format = func(*http.Request) sdk.Format { return sdk.DefaultFormat(i18n.Default) }

// T holds all parsed templates; execute by file name, e.g. "setup.html".
var T = template.Must(template.New("").Funcs(template.FuncMap{
	"v":        func() string { return AssetVersion },
	"t":        i18n.T,
	"langs":    i18n.Supported,
	"icon":     Icon,
	"linkIcon": LinkIcon,
	"upper":    strings.ToUpper,
	// under reports whether path is section or a page inside it, for the admin menu's current item.
	"under": func(path, section string) bool { return path == section || strings.HasPrefix(path, section+"/") },
}).ParseFS(files, "templates/*.html"))

// Assets serves /assets/* with a long cache.
func Assets() http.Handler {
	sub, _ := fs.Sub(files, "assets")
	fsrv := http.StripPrefix("/assets/", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fsrv.ServeHTTP(w, r)
	})
}

// PagePath is the address of the page the visitor sees. After a form post that page is the one the form was
// sent from, so a language switch sent from it returns to an address that opens with GET.
func PagePath(r *http.Request) string {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Path
	}
	if ref, err := url.Parse(r.Referer()); err == nil && strings.HasPrefix(ref.Path, "/") {
		return ref.Path
	}
	// No referer: fall back to the section the form belongs to (/admin/publish → /admin).
	section := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0]
	if section == "" {
		return "/"
	}
	return "/" + section
}

// Render writes an admin or setup page. The template also gets L (the language), Fmt (how dates and numbers
// are written), Path, and Nav (the admin frame's menu and account; empty outside /admin).
func Render(w http.ResponseWriter, r *http.Request, status int, name string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["L"] = Locale(r)
	data["Fmt"] = Format(r)
	data["Path"] = PagePath(r)
	data["Nav"] = AdminNav{}
	if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
		data["Nav"] = Admin(r)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = T.ExecuteTemplate(w, name, data)
}
