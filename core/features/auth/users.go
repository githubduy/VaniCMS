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
	username := strings.TrimSpace(r.FormValue("username"))
	if username != "" && !ValidUsername(username) {
		errs = append(errs, "users.error.username")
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
		if username != "" {
			_ = u.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users WHERE username = ? COLLATE NOCASE`, username).Scan(&n)
			if n > 0 {
				errs = append(errs, "users.error.taken")
			}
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
	res, err := u.DB.ExecContext(r.Context(), `INSERT INTO users (email, username, name, password_hash, role) VALUES (?, ?, ?, ?, ?)`, email, username, name, hash, role)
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

// The statements that change one user. The two that take access away from an administrator also keep at least one
// active administrator. That rule is part of the same statement that changes the row, so the check and the change
// happen together: two administrators who demote or disable each other at the same moment cannot both succeed,
// because the second statement sees the first one's change.
const (
	keepOneAdmin = ` AND NOT (role = 'admin' AND disabled = 0 AND NOT EXISTS (SELECT 1 FROM users WHERE role = 'admin' AND disabled = 0 AND id <> ?))`
	setRoleSQL   = `UPDATE users SET role = ? WHERE id = ?`
	demoteSQL    = setRoleSQL + keepOneAdmin
	disableSQL   = `UPDATE users SET disabled = 1 WHERE id = ?` + keepOneAdmin
	enableSQL    = `UPDATE users SET disabled = 0 WHERE id = ?`
)

func (u *Users) setRole(w http.ResponseWriter, r *http.Request) {
	id, role := targetID(r), r.FormValue("role")
	var errs []string
	switch {
	case role != sdk.RoleAdmin && role != sdk.RoleEditor:
		errs = append(errs, "users.error.role")
	case id == UserID(r, u.DB):
		errs = append(errs, "users.error.self")
	}
	if len(errs) > 0 {
		u.render(w, r, http.StatusUnprocessableEntity, errs, false)
		return
	}
	query, args := setRoleSQL, []any{role, id}
	if role != sdk.RoleAdmin {
		query, args = demoteSQL, []any{role, id, id}
	}
	if !u.changed(w, r, query, args, id) {
		return
	}
	u.audit(r, "user.role_changed", id, role)
	http.Redirect(w, r, "/admin/users?saved=1", http.StatusSeeOther)
}

func (u *Users) setDisabled(w http.ResponseWriter, r *http.Request) {
	id, off := targetID(r), r.FormValue("disabled") == "1"
	if id == UserID(r, u.DB) {
		u.render(w, r, http.StatusUnprocessableEntity, []string{"users.error.self"}, false)
		return
	}
	query, args := enableSQL, []any{id}
	if off {
		query, args = disableSQL, []any{id, id}
	}
	if !u.changed(w, r, query, args, id) {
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

// changed runs the statement that changes one user and reports whether a row changed. When none did, it answers the
// request: 404 when there is no such user, otherwise the last-administrator rule refused the change.
func (u *Users) changed(w http.ResponseWriter, r *http.Request, query string, args []any, id int64) bool {
	res, err := u.DB.ExecContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return false
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return true
	}
	var found int
	_ = u.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users WHERE id = ?`, id).Scan(&found)
	if found == 0 {
		http.NotFound(w, r)
		return false
	}
	u.render(w, r, http.StatusUnprocessableEntity, []string{"users.error.last"}, false)
	return false
}

func (u *Users) audit(r *http.Request, action string, id int64, detail string) {
	_, _ = u.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'user', ?, ?)`,
		UserID(r, u.DB), action, id, detail)
}
