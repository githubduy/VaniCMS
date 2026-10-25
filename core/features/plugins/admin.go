package plugins

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/csrf"
	"github.com/vanicms/vanicms/core/web"
)

// maxUpload caps an install upload: a plugin zip is a program and its files, far below this.
const maxUpload = 110 << 20

// restartDelay gives the browser time to receive the page that says VaniCMS is restarting.
const restartDelay = 800 * time.Millisecond

// installErrors are the messages an install can end with; the page shows only these keys.
var installErrors = map[string]bool{"plugins.install.size": true, "plugins.install.nofile": true,
	"plugins.install.notzip": true, "plugins.install.layout": true, "plugins.install.badid": true,
	"plugins.install.exists": true, "plugins.install.badplugin": true, "plugins.uninstall.first": true}

// Admin is the Module Manager's page: what each plugin does now, the switch, installing from a zip and restarting.
type Admin struct {
	DB      *sql.DB
	Manager *Manager
	Restart chan<- struct{} // asks the program to restart; nil leaves the restart out
}

// Register adds the routes.
func (a *Admin) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/plugins", a.list)
	m.HandleFunc("POST /admin/plugins/{id}/enabled", a.set)
	m.HandleFunc("POST /admin/plugins/install", a.install)
	m.HandleFunc("GET /admin/plugins/restart", a.askRestart)
	m.HandleFunc("POST /admin/plugins/restart", a.restart)
	m.HandleFunc("GET /admin/plugins/{id}/uninstall", a.askUninstall)
	m.HandleFunc("POST /admin/plugins/{id}/uninstall", a.uninstall)
}

// list shows every plugin folder with its state and switch, and the install form.
func (a *Admin) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	statuses := a.Manager.Statuses()
	pending := false
	for _, st := range statuses {
		pending = pending || st.State == "plugins.pending_start" || st.State == "plugins.pending_stop"
	}
	web.Render(w, r, http.StatusOK, "plugins.html", map[string]any{"Title": "plugins.title",
		"Plugins": statuses, "Saved": q.Get("saved") == "1", "Installed": q.Get("installed"),
		"Error": knownError(q.Get("error")), "Pending": pending, "CanRestart": a.Restart != nil,
		"Removed": q.Get("removed")})
}

// knownError returns the key when it is an install message, and "" otherwise.
func knownError(key string) string {
	if installErrors[key] {
		return key
	}
	return ""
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

// install takes a plugin zip from the form and installs it. The plugin starts at the next start.
func (a *Admin) install(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			a.refuse(w, r, "plugins.install.size")
			return
		}
		a.refuse(w, r, "plugins.install.nofile")
		return
	}
	if !csrf.Verify(r) {
		http.Error(w, i18n.T(web.Locale(r), "plugins.install.form"), http.StatusForbidden)
		return
	}
	files := r.MultipartForm.File["plugin"]
	if len(files) == 0 {
		a.refuse(w, r, "plugins.install.nofile")
		return
	}
	f, err := files[0].Open()
	if err != nil {
		a.refuse(w, r, "plugins.install.nofile")
		return
	}
	defer f.Close()
	got, err := a.Manager.Install(f, files[0].Size)
	if err != nil {
		key := "plugins.install.badplugin"
		var ie *InstallError
		if errors.As(err, &ie) {
			key = ie.Key
		}
		a.refuse(w, r, key)
		return
	}
	uid, _ := a.Manager.UserOf(r)
	_, _ = a.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'plugin.installed', 'plugin', NULL, ?)`,
		uid, got.ID)
	http.Redirect(w, r, "/admin/plugins?installed="+url.QueryEscape(got.ID), http.StatusSeeOther)
}

// refuse sends the editor back to the list with the message key of the refusal.
func (a *Admin) refuse(w http.ResponseWriter, r *http.Request, key string) {
	http.Redirect(w, r, "/admin/plugins?error="+url.QueryEscape(key), http.StatusSeeOther)
}

// askRestart asks the owner to confirm the restart before the site goes offline.
func (a *Admin) askRestart(w http.ResponseWriter, r *http.Request) {
	if a.Restart == nil {
		http.NotFound(w, r)
		return
	}
	web.Render(w, r, http.StatusOK, "plugins_restart.html", map[string]any{"Title": "plugins.restart.title"})
}

// restart starts a restart of the program after the page is sent. The program shuts down, starts a new copy and
// exits; the page waits for the site to come back.
func (a *Admin) restart(w http.ResponseWriter, r *http.Request) {
	if a.Restart == nil {
		http.NotFound(w, r)
		return
	}
	uid, _ := a.Manager.UserOf(r)
	_, _ = a.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'site.restart', 'site', NULL, '')`, uid)
	time.AfterFunc(restartDelay, func() {
		select {
		case a.Restart <- struct{}{}:
		default:
		}
	})
	web.Render(w, r, http.StatusOK, "plugins_restarting.html", map[string]any{"Title": "plugins.restart.title"})
}

// askUninstall asks the owner to confirm the removal of a plugin folder.
func (a *Admin) askUninstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.known(id) {
		http.NotFound(w, r)
		return
	}
	web.Render(w, r, http.StatusOK, "plugins_uninstall.html", map[string]any{"Title": "plugins.uninstall.title", "ID": id})
}

// uninstall removes a plugin folder. A plugin that is on or running is refused, and the list says what to do first.
func (a *Admin) uninstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.known(id) {
		http.NotFound(w, r)
		return
	}
	if err := a.Manager.Uninstall(id); err != nil {
		if !errors.Is(err, errUninstallFirst) {
			http.Error(w, "could not remove the plugin", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/admin/plugins?error="+url.QueryEscape(errUninstallFirst.Error()), http.StatusSeeOther)
		return
	}
	uid, _ := a.Manager.UserOf(r)
	_, _ = a.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'plugin.uninstalled', 'plugin', NULL, ?)`,
		uid, id)
	http.Redirect(w, r, "/admin/plugins?removed="+url.QueryEscape(id), http.StatusSeeOther)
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
