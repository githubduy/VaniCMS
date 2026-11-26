// Package setup is the first-run wizard (journey 00:25 → 01:30): admin → site type → theme.
// Until it finishes every page redirects to /setup; afterwards /setup is gone.
package setup

import (
	"database/sql"
	"net/http"
	"net/mail"
	"strings"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/core/web"
)

// Variant is a site type offered in step 2.
type Variant struct {
	ID, Name, Desc string
	Ready          bool
}

// Theme is a built-in theme offered in step 3.
type Theme struct{ ID, Name, Desc, A, B string }

// Themes are the built-in themes: each has its own folder under web/themes.
var Themes = []Theme{
	{"aurora", "Aurora", "theme.aurora.desc", "#7c4dff", "#ffd6e7"},
	{"market", "Market", "theme.market.desc", "#0f7b4b", "#f4f1e8"},
	{"minimal", "Minimal", "theme.minimal.desc", "#111111", "#ffffff"},
	{"industrial", "Industrial", "theme.industrial.desc", "#2e3a46", "#e9ecef"},
	{"flower", "Flower & fruit", "theme.flower.desc", "#b5486e", "#fdf0f3"},
}

// Wizard serves /setup. VariantsFrom returns variants provided by running plugins (id → name).
type Wizard struct {
	DB           *sql.DB
	VariantsFrom func() map[string]string
	Hooks        Hooks // told when the owner chooses the site type; nil leaves them out
}

// Hooks is what the setup needs from the plugins: actions that announce an event.
type Hooks interface {
	Act(name string, payload map[string]any)
}

// Done reports whether setup has finished.
func (s *Wizard) Done(r *http.Request) bool {
	return settings.Get(r.Context(), s.DB, "core", "setup_done", "") == "1"
}

// Guard redirects everything except /setup and /assets to /setup until setup is done.
func (s *Wizard) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !httpx.Under(p, "/setup") && !strings.HasPrefix(p, "/assets/") && p != "/healthz" && !s.Done(r) {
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
	s.render(w, r, http.StatusOK, s.step(r), "", "admin", "", "admin@local.com")
}

func (s *Wizard) render(w http.ResponseWriter, r *http.Request, status int, step, errMsg, account, name, email string) {
	web.Render(w, r, status, "setup.html", map[string]any{
		"Title": "setup.title", "Step": step, "Error": errMsg, "Account": account, "Name": name, "Email": email,
		"Variants": s.variants(), "Themes": Themes,
	})
}

func (s *Wizard) variants() []Variant {
	have := s.VariantsFrom()
	out := []Variant{{ID: "webshop", Name: "variant.webshop", Desc: "variant.webshop.desc"}}
	out[0].Ready = have["webshop"] != ""
	return append(out,
		Variant{ID: "news", Name: "variant.news", Desc: "variant.news.desc"},
		Variant{ID: "business", Name: "variant.business", Desc: "variant.business.desc"})
}

// allowed checks CSRF, that setup is still open, and that the step is the expected one.
// After step 1 only the person who created the admin (their session) may continue.
func (s *Wizard) allowed(w http.ResponseWriter, r *http.Request, step string) bool {
	if s.Done(r) || s.step(r) != step || (step != "admin" && auth.UserID(r, s.DB) == 0) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

// admin creates the first account. Only the account name and the password are needed; the display name defaults to the
// account name, and the email is optional.
func (s *Wizard) admin(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, r, "admin") {
		return
	}
	account, name, email := strings.TrimSpace(r.FormValue("account")), strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("email"))
	pw := r.FormValue("password")
	if !auth.ValidUsername(account) {
		s.render(w, r, http.StatusUnprocessableEntity, "admin", "setup.error.account", account, name, email)
		return
	}
	if email != "" {
		if _, err := mail.ParseAddress(email); err != nil {
			s.render(w, r, http.StatusUnprocessableEntity, "admin", "setup.error.email", account, name, email)
			return
		}
	}
	if name == "" {
		name = account
	}
	if msg := auth.WeakPassword(pw); msg != "" {
		s.render(w, r, http.StatusUnprocessableEntity, "admin", msg, account, name, email)
		return
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO users (email, username, name, password_hash, role) VALUES (?, ?, ?, ?, 'admin')`, email, account, name, hash)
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
		s.render(w, r, http.StatusUnprocessableEntity, "variant", "setup.error.variant", "", "", "")
		return
	}
	_ = settings.Set(r.Context(), s.DB, "core", "site_variant", v)
	if v == "webshop" {
		if err := s.starter(r.Context(), web.Locale(r)); err != nil {
			http.Error(w, "could not create the starter pages", http.StatusInternalServerError)
			return
		}
	}
	if s.Hooks != nil {
		s.Hooks.Act("setup.variant", map[string]any{"variant": v, "lang": web.Locale(r)})
	}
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
		s.render(w, r, http.StatusUnprocessableEntity, "theme", "setup.error.theme", "", "", "")
		return
	}
	_ = settings.Set(r.Context(), s.DB, "core", "theme", t)
	_ = settings.Set(r.Context(), s.DB, "core", "setup_done", "1")
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
