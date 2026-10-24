package plugins

import (
	"database/sql"
	"net/http"
	"path/filepath"

	"github.com/vanicms/vanicms/core/web"
)

// Admin is the Module Manager's page: turn each plugin on or off. A change takes effect at the next start.
type Admin struct {
	DB      *sql.DB
	Manager *Manager
}

// Register adds the routes.
func (a *Admin) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/plugins", a.list)
	m.HandleFunc("POST /admin/plugins/{id}/enabled", a.set)
}

// list shows every plugin folder with its switch.
func (a *Admin) list(w http.ResponseWriter, r *http.Request) {
	web.Render(w, r, http.StatusOK, "plugins.html", map[string]any{"Title": "plugins.title",
		"Plugins": a.Manager.Statuses(), "Saved": r.URL.Query().Get("saved") == "1"})
}

// set turns a plugin on (enabled=1) or off (enabled=0). Only a plugin folder that exists can be switched.
func (a *Admin) set(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.known(id) {
		http.NotFound(w, r)
		return
	}
	on := 0
	if r.FormValue("enabled") == "1" {
		on = 1
	}
	if _, err := a.DB.ExecContext(r.Context(), `INSERT INTO plugins (id, enabled) VALUES (?, ?)
		ON CONFLICT(id) DO UPDATE SET enabled = excluded.enabled`, id, on); err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	action := "plugin.disabled"
	if on == 1 {
		action = "plugin.enabled"
	}
	uid, _ := a.Manager.UserOf(r)
	_, _ = a.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'plugin', NULL, ?)`,
		uid, action, id)
	http.Redirect(w, r, "/admin/plugins?saved=1", http.StatusSeeOther)
}

// known reports whether a plugin folder with this id exists.
func (a *Admin) known(id string) bool {
	for _, exe := range a.Manager.Discover() {
		if filepath.Base(filepath.Dir(exe)) == id {
			return true
		}
	}
	return false
}
