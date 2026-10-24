// Package setup is the first-run wizard (journey 00:25 → 01:30): admin → site type → theme.
// Until it finishes every page redirects to /setup; afterwards /setup is gone.
package setup

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/mail"
	"strings"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/web"
)

// Variant is a site type offered in step 2.
type Variant struct {
	ID, Name, Desc string
	Ready          bool
}

// Theme is a built-in theme offered in step 3.
type Theme struct{ ID, Name, Desc, A, B string }

// Themes are the three built-in themes (real templates arrive in M4).
var Themes = []Theme{
	{"aurora", "Aurora", "Soft gradients, big photos", "#7c4dff", "#ffd6e7"},
	{"market", "Market", "Dense grid for many products", "#0f7b4b", "#f4f1e8"},
	{"minimal", "Minimal", "Black, white, lots of space", "#111111", "#ffffff"},
}

// Wizard serves /setup. VariantsFrom returns variants provided by running plugins (id → name).
type Wizard struct {
	DB           *sql.DB
	VariantsFrom func() map[string]string
}

// Done reports whether setup has finished.
func (s *Wizard) Done(r *http.Request) bool {
	return settings.Get(r.Context(), s.DB, "core", "setup_done", "") == "1"
}

// Guard redirects everything except /setup and /assets to /setup until setup is done.
func (s *Wizard) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/setup") && !strings.HasPrefix(p, "/assets/") && p != "/healthz" && !s.Done(r) {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Register adds the wizard routes.
func (s *Wizard) Register(m *http.ServeMux) {
	m.HandleFunc("GET /setup", s.page)
	m.HandleFunc("POST /setup/admin", s.admin)
	m.HandleFunc("POST /setup/variant", s.variant)
	m.HandleFunc("POST /setup/theme", s.theme)
}

func (s *Wizard) step(r *http.Request) string {
	var n int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&n)
	switch {
	case n == 0:
		return "admin"
	case settings.Get(r.Context(), s.DB, "core", "site_variant", "") == "":
		return "variant"
	default:
		return "theme"
	}
}

func (s *Wizard) page(w http.ResponseWriter, r *http.Request) {
	if s.Done(r) {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, http.StatusOK, s.step(r), "", "", "")
}

func (s *Wizard) render(w http.ResponseWriter, r *http.Request, status int, step, errMsg, name, email string) {
	web.Render(w, status, "setup.html", map[string]any{
		"Title": "Set up VaniCMS", "Step": step, "Error": errMsg, "Name": name, "Email": email,
		"CSRF": csrfToken(w, r), "Variants": s.variants(), "Themes": Themes,
	})
}

func (s *Wizard) variants() []Variant {
	have := s.VariantsFrom()
	out := []Variant{{ID: "webshop", Name: "Web Shop", Desc: "Sell products, take orders"}}
	out[0].Ready = have["webshop"] != ""
	return append(out,
		Variant{ID: "news", Name: "News", Desc: "Articles and categories"},
		Variant{ID: "business", Name: "Business", Desc: "Services, team, contact"})
}

// allowed checks CSRF, that setup is still open, and that the step is the expected one.
// After step 1 only the person who created the admin (their session) may continue.
func (s *Wizard) allowed(w http.ResponseWriter, r *http.Request, step string) bool {
	if s.Done(r) || !csrfOK(r) || s.step(r) != step || (step != "admin" && auth.UserID(r, s.DB) == 0) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Wizard) admin(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r, "admin") {
		return
	}
	name, email, pw := strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("email")), r.FormValue("password")
	if _, err := mail.ParseAddress(email); err != nil || name == "" {
		s.render(w, r, http.StatusUnprocessableEntity, "admin", "Enter your name and a valid email.", name, email)
		return
	}
	if msg := auth.WeakPassword(pw); msg != "" {
		s.render(w, r, http.StatusUnprocessableEntity, "admin", msg, name, email)
		return
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO users (email, name, password_hash, role) VALUES (?, ?, ?, 'admin')`, email, name, hash)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	id, _ := res.LastInsertId()
	if err := auth.StartSession(w, r, s.DB, id); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

func (s *Wizard) variant(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r, "variant") {
		return
	}
	v := r.FormValue("variant")
	if s.VariantsFrom()[v] == "" {
		s.render(w, r, http.StatusUnprocessableEntity, "variant", "That site type is not available yet.", "", "")
		return
	}
	_ = settings.Set(r.Context(), s.DB, "core", "site_variant", v)
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

func (s *Wizard) theme(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r, "theme") {
		return
	}
	t := r.FormValue("theme")
	ok := false
	for _, th := range Themes {
		ok = ok || th.ID == t
	}
	if !ok {
		s.render(w, r, http.StatusUnprocessableEntity, "theme", "Pick one of the themes.", "", "")
		return
	}
	_ = settings.Set(r.Context(), s.DB, "core", "theme", t)
	_ = settings.Set(r.Context(), s.DB, "core", "setup_done", "1")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Double-submit CSRF: random cookie + same value in the form.
const csrfCookie = "vani_csrf"

func csrfToken(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == 32 {
		return c.Value
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	v := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: v, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return v
}

func csrfOK(r *http.Request) bool {
	c, err := r.Cookie(csrfCookie)
	return err == nil && c.Value != "" && subtle.ConstantTimeCompare([]byte(c.Value), []byte(r.FormValue("csrf"))) == 1
}
