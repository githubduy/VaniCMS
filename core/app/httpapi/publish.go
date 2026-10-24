package httpapi

import (
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// publicGate shows a "Coming soon" page for the storefront until the owner publishes the store.
// The owner, logged in as admin, always sees the real site, so the store can be previewed.
func (s *Server) publicGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if settings.Get(r.Context(), s.DB, "core", "published", "") == "1" || !isStorefront(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if id := auth.UserID(r, s.DB); id != 0 && auth.Role(r, s.DB, id) == "admin" {
			next.ServeHTTP(w, r)
			return
		}
		lang := web.Locale(r)
		s.Theme.Write(w, r, sdk.Page{Status: http.StatusServiceUnavailable, Title: i18n.T(lang, "gate.title"), NoIndex: true,
			Body: "<h1>" + i18n.T(lang, "gate.title") + "</h1><p>" + i18n.T(lang, "gate.body") + "</p>"})
	})
}

// isStorefront reports whether a path belongs to the public shop. Owner, setup, login and assets stay open.
func isStorefront(p string) bool {
	for _, prefix := range []string{"/admin", "/setup", "/login", "/logout", "/assets/", "/theme/", "/uploads/", "/healthz", "/robots.txt", "/password"} {
		if httpx.Under(p, strings.TrimSuffix(prefix, "/")) {
			return false
		}
	}
	return true
}

// dashboard is the owner's home page: the publish switch, the readiness checks and the menu.
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, status int, problems []string) {
	ctx := r.Context()
	get := func(k string) string { return settings.Get(ctx, s.DB, "core", k, "") }
	web.Render(w, r, status, "admin.html", map[string]any{
		"Title":         "admin.title",
		"Links":         s.linksFor(r),
		"CanPublish":    auth.Can(r, s.DB, sdk.CapPublish),
		"CanSettings":   auth.Can(r, s.DB, sdk.CapManageSettings),
		"CanUsers":      auth.Can(r, s.DB, sdk.CapManageUsers),
		"CanBackup":     auth.Can(r, s.DB, sdk.CapManageBackup),
		"CanPlugins":    auth.Can(r, s.DB, sdk.CapManagePlugins),
		"CanContent":    auth.Can(r, s.DB, sdk.CapEditContent),
		"Checks":        s.Plugins.Checks(ctx),
		"Problems":      problems,
		"Published":     get("published") == "1",
		"JustPublished": r.URL.Query().Get("published") == "1",
		"Base":          httpx.BaseURL(r, get),
	})
}

// publish opens the store when every readiness check passes; otherwise it shows what is missing.
func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var failing []string
	for _, c := range s.Plugins.Checks(ctx) {
		if !c.OK {
			failing = append(failing, c.Label)
		}
	}
	if len(failing) > 0 {
		s.dashboard(w, r, http.StatusUnprocessableEntity, failing)
		return
	}
	if err := settings.Set(ctx, s.DB, "core", "published", "1"); err != nil {
		http.Error(w, "Could not publish", http.StatusInternalServerError)
		return
	}
	s.audit(r, "site.published")
	http.Redirect(w, r, "/admin?published=1", http.StatusSeeOther)
}

func (s *Server) unpublish(w http.ResponseWriter, r *http.Request) {
	if err := settings.Set(r.Context(), s.DB, "core", "published", "0"); err != nil {
		http.Error(w, "Could not take the store offline", http.StatusInternalServerError)
		return
	}
	s.audit(r, "site.unpublished")
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (s *Server) audit(r *http.Request, action string) {
	_, _ = s.DB.ExecContext(r.Context(),
		`INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'site', NULL, '')`,
		auth.UserID(r, s.DB), action)
}

// linksFor returns the plugin links this user may see.
func (s *Server) linksFor(r *http.Request) []sdk.Link {
	var out []sdk.Link
	for _, l := range s.Plugins.AdminLinks() {
		if l.Cap == "" || auth.Can(r, s.DB, l.Cap) {
			out = append(out, l)
		}
	}
	return out
}
