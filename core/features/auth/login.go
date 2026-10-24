package auth

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/web"
)

const (
	maxFails = 5
	lockFor  = 15 * time.Minute
)

// Pages serves /login and /logout.
type Pages struct{ DB *sql.DB }

// Register adds the routes.
func (p *Pages) Register(m *http.ServeMux) {
	m.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { p.form(w, http.StatusOK, "", "") })
	m.HandleFunc("POST /login", p.login)
	m.HandleFunc("POST /logout", p.logout)
}

func (p *Pages) form(w http.ResponseWriter, status int, email, msg string) {
	web.Render(w, status, "login.html", map[string]string{"Title": "Log in", "Email": email, "Error": msg})
}

func (p *Pages) login(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	var id int64
	var hash string
	var fails int
	var locked sql.NullString
	err := p.DB.QueryRowContext(r.Context(), `SELECT id, password_hash, failed_logins, locked_until FROM users WHERE email = ?`, email).
		Scan(&id, &hash, &fails, &locked)
	now := time.Now().UTC()
	if err == nil && locked.Valid {
		if until, perr := time.Parse(time.RFC3339, locked.String); perr == nil && now.Before(until) {
			p.form(w, http.StatusTooManyRequests, email, "Too many attempts. Try again in 15 minutes.")
			return
		}
	}
	if err != nil || !CheckPassword(hash, r.FormValue("password")) {
		if err == nil {
			fails++
			var lock any
			if fails >= maxFails {
				lock, fails = now.Add(lockFor).Format(time.RFC3339), 0
			}
			_, _ = p.DB.ExecContext(r.Context(), `UPDATE users SET failed_logins = ?, locked_until = ? WHERE id = ?`, fails, lock, id)
		}
		p.form(w, http.StatusUnauthorized, email, "Wrong email or password.")
		return
	}
	_, _ = p.DB.ExecContext(r.Context(), `UPDATE users SET failed_logins = 0, locked_until = NULL WHERE id = ?`, id)
	if err := StartSession(w, r, p.DB, id); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (p *Pages) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		_, _ = p.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE id_hash = ?`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// Role returns the role of a user id, or "".
func Role(r *http.Request, db *sql.DB, id int64) string {
	var role string
	_ = db.QueryRowContext(r.Context(), `SELECT role FROM users WHERE id = ?`, id).Scan(&role)
	return role
}

// RequireAdmin protects /admin/*: API calls get 401, pages are redirected to /login.
func RequireAdmin(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/admin") {
			id := UserID(r, db)
			if id == 0 || Role(r, db, id) != "admin" {
				if strings.HasPrefix(r.URL.Path, "/admin/api/") {
					http.Error(w, "login required", http.StatusUnauthorized)
				} else {
					http.Redirect(w, r, "/login", http.StatusSeeOther)
				}
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SameOrigin refuses state-changing requests sent by another site (CSRF defence for every form,
// including plugin forms that the core only proxies). Requests without Origin/Referer (CLI tools) pass.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			src := r.Header.Get("Origin")
			if src == "" {
				src = r.Header.Get("Referer")
			}
			if src != "" && src != "null" && !sameHost(src, r.Host) {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
			if src == "null" {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sameHost(origin, host string) bool {
	for _, scheme := range []string{"http://", "https://"} {
		if o := strings.TrimPrefix(origin, scheme); o != origin {
			if i := strings.IndexByte(o, '/'); i >= 0 {
				o = o[:i]
			}
			return strings.EqualFold(o, host)
		}
	}
	return false
}
