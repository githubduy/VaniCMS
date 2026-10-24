package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/features/mail"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/core/web"
)

// resetFor is how long a reset link works.
const resetFor = time.Hour

// Reset is the password reset by email. A link works for an hour, and only once.
type Reset struct {
	DB   *sql.DB
	Mail *mail.Service
}

// resetLink is a reset link that is still valid: its row and the user it belongs to.
type resetLink struct {
	ID, User int64
}

// Register adds the routes.
func (rs *Reset) Register(m *http.ServeMux) {
	m.HandleFunc("GET /password/forgot", rs.forgotForm)
	m.HandleFunc("POST /password/forgot", rs.forgot)
	m.HandleFunc("GET /password/reset", rs.resetForm)
	m.HandleFunc("POST /password/reset", rs.reset)
}

// forgotForm shows the form that asks for the email address.
func (rs *Reset) forgotForm(w http.ResponseWriter, r *http.Request) {
	web.Render(w, r, http.StatusOK, "forgot.html", map[string]any{"Title": "password.forgot.title", "Sent": false})
}

// forgot gives the same answer whether or not the address has an account, so the form cannot be used to find accounts.
func (rs *Reset) forgot(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	var id int64
	if err := rs.DB.QueryRowContext(r.Context(), `SELECT id FROM users WHERE email = ? AND disabled = 0`, email).Scan(&id); err == nil {
		rs.issue(r, id, email)
	}
	web.Render(w, r, http.StatusOK, "forgot.html", map[string]any{"Title": "password.forgot.title", "Sent": true})
}

// issue stores a new one-time token for a user (only its hash is kept) and queues the email that carries the link.
func (rs *Reset) issue(r *http.Request, id int64, email string) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().UTC().Add(resetFor).Format("2006-01-02 15:04:05")
	if _, err := rs.DB.ExecContext(r.Context(), `INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
		id, hashToken(token), expires); err != nil {
		return
	}
	get := func(k string) string { return settings.Get(r.Context(), rs.DB, "core", k, "") }
	lang := web.Locale(r)
	link := httpx.BaseURL(r, get) + "/password/reset?token=" + token
	_ = rs.Mail.Enqueue(r.Context(), email, i18n.T(lang, "mail.reset.subject"), fmt.Sprintf(i18n.T(lang, "mail.reset.body"), link))
}

// resetForm shows the form for a new password, or says that the link is not valid.
func (rs *Reset) resetForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if _, ok := rs.lookup(r, token); !ok {
		web.Render(w, r, http.StatusBadRequest, "reset.html", map[string]any{"Title": "password.reset.title", "Invalid": true})
		return
	}
	web.Render(w, r, http.StatusOK, "reset.html", map[string]any{"Title": "password.reset.title", "Token": token})
}

// reset saves the new password while the link is still valid. Every session of the user ends.
func (rs *Reset) reset(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	lk, ok := rs.lookup(r, token)
	if !ok {
		web.Render(w, r, http.StatusBadRequest, "reset.html", map[string]any{"Title": "password.reset.title", "Invalid": true})
		return
	}
	pw := r.FormValue("password")
	var errs []string
	if msg := WeakPassword(pw); msg != "" {
		errs = append(errs, msg)
	}
	if pw != r.FormValue("confirm") {
		errs = append(errs, "password.error.mismatch")
	}
	if len(errs) > 0 {
		web.Render(w, r, http.StatusUnprocessableEntity, "reset.html", map[string]any{"Title": "password.reset.title", "Token": token, "Errors": errs})
		return
	}
	hash, err := HashPassword(pw)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	ctx := r.Context()
	tx, err := rs.DB.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	steps := []struct {
		query string
		args  []any
	}{
		{`UPDATE users SET password_hash = ?, failed_logins = 0, locked_until = NULL WHERE id = ?`, []any{hash, lk.User}},
		{`UPDATE password_resets SET used_at = ? WHERE id = ?`, []any{now, lk.ID}},
		{`DELETE FROM sessions WHERE user_id = ?`, []any{lk.User}},
	}
	for _, s := range steps {
		if _, err := tx.ExecContext(ctx, s.query, s.args...); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/login?reset=1", http.StatusSeeOther)
}

// lookup finds the user of a reset link that is not used and not expired.
func (rs *Reset) lookup(r *http.Request, token string) (resetLink, bool) {
	var lk resetLink
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	err := rs.DB.QueryRowContext(r.Context(), `SELECT id, user_id FROM password_resets
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`, hashToken(token), now).Scan(&lk.ID, &lk.User)
	return lk, err == nil
}
