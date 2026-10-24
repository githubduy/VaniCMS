package auth

import (
	"database/sql"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Users serves the people who can sign in and their roles. Only administrators reach these pages (see Guard).
type Users struct{ DB *sql.DB }

// Register adds the routes.
func (u *Users) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/users", u.list)
	m.HandleFunc("POST /admin/users", u.create)
	m.HandleFunc("POST /admin/users/{id}/role", u.setRole)
	m.HandleFunc("POST /admin/users/{id}/disabled", u.setDisabled)
}

type userRow struct {
	ID       int64
	Name     string
	Email    string
	Role     string
	Disabled bool
}

func (u *Users) list(w http.ResponseWriter, r *http.Request) {
	u.render(w, r, http.StatusOK, nil, r.URL.Query().Get("saved") == "1")
}

func (u *Users) render(w http.ResponseWriter, r *http.Request, status int, errs []string, saved bool) {
	rows, err := u.DB.QueryContext(r.Context(), `SELECT id, name, email, role, disabled FROM users ORDER BY id`)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var list []userRow
	for rows.Next() {
		var x userRow
		var disabled int
		if err := rows.Scan(&x.ID, &x.Name, &x.Email, &x.Role, &disabled); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		x.Disabled = disabled == 1
		list = append(list, x)
	}
	web.Render(w, r, status, "users.html", map[string]any{"Title": "users.title", "Users": list,
		"Me": UserID(r, u.DB), "Errors": errs, "Saved": saved})
}

func (u *Users) create(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	role := r.FormValue("role")
	pw := r.FormValue("password")
	var errs []string
	if name == "" || len([]rune(name)) > 120 {
		errs = append(errs, "users.error.name")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		errs = append(errs, "users.error.email")
	}
	if role != sdk.RoleAdmin && role != sdk.RoleEditor {
		errs = append(errs, "users.error.role")
	}
	if msg := WeakPassword(pw); msg != "" {
		errs = append(errs, msg)
	}
	if len(errs) == 0 {
		var n int
		_ = u.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users WHERE email = ?`, email).Scan(&n)
		if n > 0 {
			errs = append(errs, "users.error.taken")
		}
	}
	if len(errs) > 0 {
		u.render(w, r, http.StatusUnprocessableEntity, errs, false)
		return
	}
	hash, err := HashPassword(pw)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	res, err := u.DB.ExecContext(r.Context(), `INSERT INTO users (email, name, password_hash, role) VALUES (?, ?, ?, ?)`, email, name, hash, role)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	id, _ := res.LastInsertId()
	u.audit(r, "user.created", id, role)
	http.Redirect(w, r, "/admin/users?saved=1", http.StatusSeeOther)
}

// targetID reads the user id from the path; 0 when it is not a number.
func targetID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (u *Users) setRole(w http.ResponseWriter, r *http.Request) {
	id, role := targetID(r), r.FormValue("role")
	var errs []string
	switch {
	case role != sdk.RoleAdmin && role != sdk.RoleEditor:
		errs = append(errs, "users.error.role")
	case id == UserID(r, u.DB):
		errs = append(errs, "users.error.self")
	case role != sdk.RoleAdmin && u.isLastActiveAdmin(r, id):
		errs = append(errs, "users.error.last")
	}
	if len(errs) > 0 {
		u.render(w, r, http.StatusUnprocessableEntity, errs, false)
		return
	}
	res, err := u.DB.ExecContext(r.Context(), `UPDATE users SET role = ? WHERE id = ?`, role, id)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.NotFound(w, r)
		return
	}
	u.audit(r, "user.role_changed", id, role)
	http.Redirect(w, r, "/admin/users?saved=1", http.StatusSeeOther)
}

func (u *Users) setDisabled(w http.ResponseWriter, r *http.Request) {
	id, off := targetID(r), r.FormValue("disabled") == "1"
	var errs []string
	switch {
	case id == UserID(r, u.DB):
		errs = append(errs, "users.error.self")
	case off && u.isLastActiveAdmin(r, id):
		errs = append(errs, "users.error.last")
	}
	if len(errs) > 0 {
		u.render(w, r, http.StatusUnprocessableEntity, errs, false)
		return
	}
	flag := 0
	if off {
		flag = 1
	}
	res, err := u.DB.ExecContext(r.Context(), `UPDATE users SET disabled = ? WHERE id = ?`, flag, id)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.NotFound(w, r)
		return
	}
	if off { // sign the user out everywhere
		_, _ = u.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id = ?`, id)
	}
	action := "user.enabled"
	if off {
		action = "user.disabled"
	}
	u.audit(r, action, id, "")
	http.Redirect(w, r, "/admin/users?saved=1", http.StatusSeeOther)
}

// isLastActiveAdmin reports whether id is the only administrator who can still sign in.
func (u *Users) isLastActiveAdmin(r *http.Request, id int64) bool {
	var role string
	var disabled int
	if err := u.DB.QueryRowContext(r.Context(), `SELECT role, disabled FROM users WHERE id = ?`, id).Scan(&role, &disabled); err != nil {
		return false
	}
	if role != sdk.RoleAdmin || disabled == 1 {
		return false
	}
	var others int
	_ = u.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0 AND id <> ?`, id).Scan(&others)
	return others == 0
}

func (u *Users) audit(r *http.Request, action string, id int64, detail string) {
	_, _ = u.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'user', ?, ?)`,
		UserID(r, u.DB), action, id, detail)
}
