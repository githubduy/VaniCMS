package apitokens

import (
	"database/sql"
	_ "embed"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/web"
)

//go:embed api_tokens.html
var pageSource string

// page is the admin frame (layout.html from the web package) with this package's page added to it.
var page = template.Must(mustClone().New("api_tokens.html").Parse(pageSource))

func mustClone() *template.Template {
	t, err := web.T.Clone()
	if err != nil {
		panic(err)
	}
	return t
}

// Admin serves the owner's API token page. Only administrators reach it: the guard requires the settings capability.
type Admin struct{ DB *sql.DB }

// Register adds the routes.
func (a *Admin) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/api-tokens", a.list)
	m.HandleFunc("POST /admin/api-tokens", a.create)
	m.HandleFunc("POST /admin/api-tokens/{id}/revoke", a.revoke)
}

// row is one token as the page lists it. The token itself is never stored, so it is never listed.
type row struct {
	ID                int64
	Name              string
	Scopes            []string
	Created, LastUsed string
	Revoked           bool
}

// option is one scope choice of the create form.
type option struct {
	Key, Label string
	Checked    bool
}

// view is what the page shows besides the list: the form as typed, any errors, and the token just created.
type view struct {
	Name     string
	Chosen   []string
	Errors   []string
	Saved    bool
	NewToken string
}

func (a *Admin) list(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, view{Saved: r.URL.Query().Get("revoked") == "1"})
}

// create makes a token and shows it once, on this response. A reload of the page does not show it again.
func (a *Admin) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	var chosen []string
	for _, s := range Scopes {
		if slices.Contains(r.PostForm["scope"], s.Key) {
			chosen = append(chosen, s.Key)
		}
	}
	var errs []string
	if name == "" || utf8.RuneCountInString(name) > 80 {
		errs = append(errs, "apitokens.error.name")
	}
	if len(chosen) == 0 {
		errs = append(errs, "apitokens.error.scopes")
	}
	if len(errs) > 0 {
		a.render(w, r, http.StatusUnprocessableEntity, view{Name: name, Chosen: chosen, Errors: errs})
		return
	}
	token, id, err := Create(r.Context(), a.DB, name, chosen)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	a.audit(r, "api_token.created", id, name)
	a.render(w, r, http.StatusOK, view{NewToken: token})
}

// revoke stops a token at once. A revoked token stays in the list, marked as revoked.
func (a *Admin) revoke(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	res, err := a.DB.ExecContext(r.Context(), `UPDATE api_tokens SET revoked_at = datetime('now') WHERE id = ? AND revoked_at IS NULL`, id)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		a.audit(r, "api_token.revoked", id, "")
	} else {
		var found int
		_ = a.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM api_tokens WHERE id = ?`, id).Scan(&found)
		if found == 0 {
			http.NotFound(w, r)
			return
		}
	}
	http.Redirect(w, r, "/admin/api-tokens?revoked=1", http.StatusSeeOther)
}

// render shows the page with the list of tokens and the given view.
func (a *Admin) render(w http.ResponseWriter, r *http.Request, status int, v view) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT id, name, scopes, created_at, COALESCE(last_used_at, ''), revoked_at IS NOT NULL
		FROM api_tokens ORDER BY id DESC`)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var list []row
	for rows.Next() {
		var x row
		var scopes string
		var revoked int
		if err := rows.Scan(&x.ID, &x.Name, &scopes, &x.Created, &x.LastUsed, &revoked); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		x.Scopes = strings.Split(scopes, ",")
		x.Revoked = revoked == 1
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	var options []option
	for _, s := range Scopes {
		options = append(options, option{Key: s.Key, Label: s.Label, Checked: slices.Contains(v.Chosen, s.Key)})
	}
	data := map[string]any{"Title": "apitokens.title", "Rows": list, "Options": options, "Name": v.Name,
		"Errors": v.Errors, "Saved": v.Saved, "NewToken": v.NewToken,
		"L": web.Locale(r), "Fmt": web.Format(r), "Path": web.PagePath(r), "Nav": web.Admin(r)}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = page.ExecuteTemplate(w, "api_tokens.html", data)
}

// audit records who created or revoked a token. The token itself is not recorded.
func (a *Admin) audit(r *http.Request, action string, id int64, detail string) {
	_, _ = a.DB.ExecContext(r.Context(), `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'api_token', ?, ?)`,
		auth.UserID(r, a.DB), action, id, detail)
}
