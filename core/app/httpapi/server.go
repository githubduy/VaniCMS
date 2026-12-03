// Package httpapi wires core routes, the setup wizard and plugin routes into one handler.
package httpapi

import (
	"context"
	"database/sql"
	"html/template"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/core/features/apitokens"
	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/backup"
	"github.com/vanicms/vanicms/core/features/general"
	"github.com/vanicms/vanicms/core/features/mail"
	"github.com/vanicms/vanicms/core/features/media"
	"github.com/vanicms/vanicms/core/features/menu"
	"github.com/vanicms/vanicms/core/features/pages"
	"github.com/vanicms/vanicms/core/features/plugins"
	"github.com/vanicms/vanicms/core/features/seo"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/features/setup"
	"github.com/vanicms/vanicms/core/features/theme"
	"github.com/vanicms/vanicms/core/shared/csrf"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Mounter is the part of the Module Manager the router needs.
type Mounter interface {
	Mount(*http.ServeMux) []error
	Variants() map[string]string
	AdminLinks() []sdk.Link
	Nav() []sdk.Link
	Home(variant string) http.Handler
	Index(context.Context) []sdk.Entry
	Checks(context.Context) []sdk.Check
	Filter(ctx context.Context, name, value string) string
	Act(name string, payload map[string]any)
	Open(r *http.Request) bool
}

// Server holds what handlers need.
type Server struct {
	DB              *sql.DB
	Version         string
	Plugins         Mounter
	DataDir         string
	Theme           *theme.Engine
	Modules         *plugins.Admin // the Module Manager's page; nil leaves it out
	Mail            *mail.Service  // the outbox and the password reset; nil leaves them out
	AllowLocalFetch bool           // photos may be fetched from private networks (config.json allow_local_fetch)
}

// Handler returns the root handler and any plugin route conflicts.
func (s *Server) Handler() (http.Handler, []error) {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.home)
	m.HandleFunc("GET /healthz", s.health)
	m.HandleFunc("GET /language", s.language)
	m.Handle("GET /assets/", web.Assets())
	wiz := &setup.Wizard{DB: s.DB, VariantsFrom: s.Plugins.Variants, Hooks: s.Plugins}
	wiz.Register(m)
	(&auth.Pages{DB: s.DB}).Register(m)
	(&auth.Users{DB: s.DB}).Register(m)
	(&media.Service{DB: s.DB, DataDir: s.DataDir, AllowLocalFetch: s.AllowLocalFetch}).Register(m)
	s.Theme.Register(m)
	(&general.Admin{DB: s.DB}).Register(m)
	(&seo.Service{DB: s.DB, Entries: s.entries}).Register(m)
	(&backup.Service{DB: s.DB, DataDir: s.DataDir, Version: s.Version}).Register(m)
	(&pages.Service{DB: s.DB, Theme: s.Theme, Hooks: s.Plugins}).Register(m)
	(&menu.Service{DB: s.DB}).Register(m)
	(&apitokens.Admin{DB: s.DB}).Register(m)
	m.HandleFunc("GET /admin", s.admin)
	m.HandleFunc("POST /admin/publish", s.publish)
	m.HandleFunc("POST /admin/unpublish", s.unpublish)
	if s.Mail != nil {
		(&mail.Admin{Svc: s.Mail, UserEmail: s.ownerEmail}).Register(m)
		(&auth.Reset{DB: s.DB, Mail: s.Mail}).Register(m)
	}
	if s.Modules != nil {
		s.Modules.Register(m)
	}
	errs := s.Plugins.Mount(m)
	inner := markdown(auth.SameOrigin(wiz.Guard(s.publicGate(auth.Guard(s.DB, m)))))
	guarded := csrf.Protect(inner, "/admin/backup/restore", "/setup/restore", "/admin/plugins/install")
	// The API has no session and no form token: its bearer token is the whole check (see apitokens.Require).
	api := apitokens.Require(s.DB, m)
	return httpx.SecurityHeaders(apiFirst(api, webhooksFirst(inner, guarded, s.Plugins.Open))), errs
}

// apiFirst sends /api/v1 to the API gate and everything else to the site.
func apiFirst(api, site http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpx.Under(r.URL.Path, apitokens.APIPath) {
			api.ServeHTTP(w, r)
			return
		}
		site.ServeHTTP(w, r)
	})
}

// webhooksFirst sends the webhooks plugins declared past the form-token check: a sender that posts JSON has no
// token, and the plugin checks the request's own signature instead.
func webhooksFirst(open, guarded http.Handler, isWebhook func(*http.Request) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isWebhook(r) {
			open.ServeHTTP(w, r)
			return
		}
		guarded.ServeHTTP(w, r)
	})
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	s.dashboard(w, r, http.StatusOK, nil)
}

// home shows the home page of the chosen site variant's plugin, or a simple core page.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if h := s.Plugins.Home(settings.Get(r.Context(), s.DB, "core", "site_variant", "")); h != nil {
		h.ServeHTTP(w, r)
		return
	}
	name := settings.Get(r.Context(), s.DB, "core", "site_name", "VaniCMS")
	desc := settings.Get(r.Context(), s.DB, "core", "site_description", "")
	s.Theme.Write(w, r, sdk.Page{Title: name, Description: desc,
		Body:     "<h1>" + template.HTMLEscapeString(name) + "</h1><p>" + template.HTMLEscapeString(desc) + "</p>",
		Markdown: "# " + name + "\n\n" + desc + "\n"})
}

// markdown serves "/any/page.md" as the Markdown version of "/any/page" (see sdk.WantsMarkdown).
func markdown(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := r.URL.Path; r.Method == http.MethodGet && strings.HasSuffix(p, ".md") && !httpx.Under(p, "/uploads") && !httpx.Under(p, "/admin") {
			r = r.Clone(r.Context())
			r.URL.Path, r.URL.RawPath = strings.TrimSuffix(p, ".md"), ""
			if r.URL.Path == "/index" {
				r.URL.Path = "/"
			}
			r.Header.Set(sdk.HeaderWant, "markdown")
		} else {
			r.Header.Del(sdk.HeaderWant)
		}
		next.ServeHTTP(w, r)
	})
}

// entries lists the public URLs of the plugins and of the published pages, for sitemap.xml and llms.txt.
func (s *Server) entries(ctx context.Context) []sdk.Entry {
	return append(s.Plugins.Index(ctx), pages.Index(ctx, s.DB)...)
}

// ownerEmail returns the address of the signed-in user, or "".
func (s *Server) ownerEmail(r *http.Request) string {
	var email string
	_ = s.DB.QueryRowContext(r.Context(), `SELECT email FROM users WHERE id = ?`, auth.UserID(r, s.DB)).Scan(&email)
	return email
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"version":"` + s.Version + `"}`))
}
