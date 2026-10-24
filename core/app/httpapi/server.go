// Package httpapi wires core routes, the setup wizard and plugin routes into one handler.
package httpapi

import (
	"database/sql"
	"net/http"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/media"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/features/setup"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Mounter is the part of the Module Manager the router needs.
type Mounter interface {
	Mount(*http.ServeMux) []error
	Variants() map[string]string
	AdminLinks() []sdk.Link
}

// Server holds what handlers need.
type Server struct {
	DB      *sql.DB
	Version string
	Plugins Mounter
	DataDir string
}

// Handler returns the root handler and any plugin route conflicts.
func (s *Server) Handler() (http.Handler, []error) {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.home)
	m.HandleFunc("GET /healthz", s.health)
	m.Handle("GET /assets/", web.Assets())
	wiz := &setup.Wizard{DB: s.DB, VariantsFrom: s.Plugins.Variants}
	wiz.Register(m)
	(&auth.Pages{DB: s.DB}).Register(m)
	(&media.Service{DB: s.DB, DataDir: s.DataDir}).Register(m)
	m.HandleFunc("GET /admin", s.admin)
	errs := s.Plugins.Mount(m)
	return auth.SameOrigin(wiz.Guard(auth.RequireAdmin(s.DB, m))), errs
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	web.Render(w, http.StatusOK, "admin.html", map[string]any{"Title": "Admin", "Links": s.Plugins.AdminLinks()})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	web.Render(w, http.StatusOK, "home.html", map[string]string{
		"Title":   settings.Get(ctx, s.DB, "core", "site_name", "VaniCMS"),
		"Theme":   settings.Get(ctx, s.DB, "core", "theme", ""),
		"Variant": settings.Get(ctx, s.DB, "core", "site_variant", ""),
		"Version": s.Version,
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"version":"` + s.Version + `"}`))
}
