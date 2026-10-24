package mail

import (
	"net/http"
	netmail "net/mail"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
)

// Admin is the owner's mail page: the mail server, a test message, and the most recent messages.
type Admin struct {
	Svc       *Service
	UserEmail func(*http.Request) string // the address of the signed-in owner
}

// Register adds the routes.
func (a *Admin) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/mail", a.form)
	m.HandleFunc("POST /admin/mail", a.save)
	m.HandleFunc("POST /admin/mail/test", a.test)
}

// outboxRow is one line of the outbox as the page shows it.
type outboxRow struct {
	To, Subject, Status, LastError, Created string
}

// render shows the page. The password is never sent to the page.
func (a *Admin) render(w http.ResponseWriter, r *http.Request, status int, form Settings, errs []string, saved, queued bool) {
	form.Password = ""
	rows, err := a.Svc.DB.QueryContext(r.Context(), `SELECT to_addr, subject, status, last_error, created_at FROM mail_outbox ORDER BY id DESC LIMIT 10`)
	if err != nil {
		http.Error(w, "could not load the outbox", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var outbox []outboxRow
	for rows.Next() {
		var m outboxRow
		if err := rows.Scan(&m.To, &m.Subject, &m.Status, &m.LastError, &m.Created); err != nil {
			break
		}
		outbox = append(outbox, m)
	}
	web.Render(w, r, status, "mail.html", map[string]any{"Title": "mail.title", "Form": form, "Outbox": outbox,
		"Errors": errs, "Saved": saved, "Queued": queued})
}

// form shows the settings that are stored.
func (a *Admin) form(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a.render(w, r, http.StatusOK, a.Svc.Settings(r.Context()), nil, q.Get("saved") == "1", q.Get("queued") == "1")
}

// save checks the typed settings and stores them. A mistake shows the page again with the typed values.
func (a *Admin) save(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(strings.TrimSpace(r.FormValue("port")))
	st := Settings{
		Host:      strings.TrimSpace(r.FormValue("host")),
		Port:      port,
		Security:  r.FormValue("security"),
		User:      strings.TrimSpace(r.FormValue("user")),
		Password:  r.FormValue("password"),
		FromName:  strings.TrimSpace(r.FormValue("from_name")),
		FromEmail: strings.TrimSpace(r.FormValue("from_email")),
	}
	var errs []string
	if st.Host == "" || len(st.Host) > 255 || strings.ContainsAny(st.Host, " /\\") {
		errs = append(errs, "mail.error.host")
	}
	if err != nil || st.Port < 1 || st.Port > 65535 {
		errs = append(errs, "mail.error.port")
	}
	if st.Security != "none" && st.Security != "starttls" && st.Security != "tls" {
		errs = append(errs, "mail.error.security")
	}
	if _, err := netmail.ParseAddress(st.FromEmail); err != nil {
		errs = append(errs, "mail.error.from")
	}
	if len(errs) > 0 {
		a.render(w, r, http.StatusUnprocessableEntity, st, errs, false, false)
		return
	}
	if err := a.Svc.Save(r.Context(), st); err != nil {
		http.Error(w, "could not save the mail settings", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/mail?saved=1", http.StatusSeeOther)
}

// test queues a test message to the owner. It needs the mail server to be set up first.
func (a *Admin) test(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st := a.Svc.Settings(ctx)
	if !st.Configured() {
		a.render(w, r, http.StatusUnprocessableEntity, st, []string{"mail.error.notset"}, false, false)
		return
	}
	to := a.UserEmail(r)
	if to == "" {
		a.render(w, r, http.StatusUnprocessableEntity, st, []string{"mail.error.noowner"}, false, false)
		return
	}
	lang := web.Locale(r)
	if err := a.Svc.Enqueue(ctx, to, i18n.T(lang, "mail.test.subject"), i18n.T(lang, "mail.test.body")); err != nil {
		http.Error(w, "could not queue the test message", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/mail?queued=1", http.StatusSeeOther)
}
