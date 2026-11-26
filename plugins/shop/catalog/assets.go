package catalog

import (
	"embed"
	"net/http"
	"path"
)

//go:embed assets/*.css assets/*.js
var assetFS embed.FS

// assets serves the admin stylesheets and scripts of the shop: the counter look, split into base and phone files like
// the core's. Only the files that ship in the binary are served.
func (s *Shop) assets(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if path.Base(name) != name {
		http.NotFound(w, r)
		return
	}
	body, err := assetFS.ReadFile("assets/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(body)
}

// contentType is the media type of a shop asset, by its extension.
func contentType(name string) string {
	if path.Ext(name) == ".js" {
		return "text/javascript; charset=utf-8"
	}
	return "text/css; charset=utf-8"
}
