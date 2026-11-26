package support

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// policy is one of the policy pages: the title and body the owner wrote. An empty title uses the default of the language.
type policy struct {
	Slug, Title, Body string
}

// title returns the title to show in lang.
func (p policy) title(lang string) string {
	if p.Title != "" {
		return p.Title
	}
	return T(lang, "support.policy."+p.Slug)
}

// policyPage shows one policy page at /ho-tro/chinh-sach/{slug}.
func (s *Service) policyPage(w http.ResponseWriter, r *http.Request) {
	lang := sdk.Locale(r)
	p := policy{Slug: r.PathValue("slug")}
	err := s.DB.QueryRowContext(r.Context(), `SELECT title, body FROM support_policies WHERE slug = ?`, p.Slug).Scan(&p.Title, &p.Body)
	if err == sql.ErrNoRows {
		sdk.WritePage(w, sdk.Page{Status: http.StatusNotFound, Title: T(lang, "support.notfound"), NoIndex: true,
			Body: "<h1>" + T(lang, "support.notfound") + "</h1>"})
		return
	}
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	body, err := fragment("policy", map[string]any{"L": lang, "P": p})
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	sdk.WritePage(w, sdk.Page{Title: p.title(lang), Body: body, Markdown: "# " + p.title(lang) + "\n\n" + p.Body + "\n"})
}

// policies lists the policy pages for the admin.
func (s *Service) policies(w http.ResponseWriter, r *http.Request) {
	lang := sdk.Locale(r)
	var list []policy
	for _, slug := range policySlugs {
		p := policy{Slug: slug}
		_ = s.DB.QueryRowContext(r.Context(), `SELECT title, body FROM support_policies WHERE slug = ?`, slug).Scan(&p.Title, &p.Body)
		list = append(list, p)
	}
	renderAdmin(w, http.StatusOK, "policies", map[string]any{"L": lang, "List": list, "Lang": lang,
		"Title": T(lang, "support.admin.policies")})
}

// policyForm shows the editor of one policy page.
func (s *Service) policyForm(w http.ResponseWriter, r *http.Request) {
	lang := sdk.Locale(r)
	p, ok := s.loadPolicy(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	renderAdmin(w, http.StatusOK, "policy_edit", map[string]any{"L": lang, "P": p, "Saved": r.URL.Query().Get("saved") == "1",
		"Title": p.title(lang)})
}

// policySave stores the title and body of a policy page.
func (s *Service) policySave(w http.ResponseWriter, r *http.Request) {
	lang := sdk.Locale(r)
	p, ok := s.loadPolicy(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p.Title = strings.TrimSpace(r.FormValue("title"))
	p.Body = strings.TrimSpace(strings.ReplaceAll(r.FormValue("body"), "\r\n", "\n"))
	var errs []string
	if len(p.Title) > 200 {
		errs = append(errs, "support.err.title")
	}
	if len(p.Body) > 20000 {
		errs = append(errs, "support.err.policybody")
	}
	if len(errs) > 0 {
		renderAdmin(w, http.StatusUnprocessableEntity, "policy_edit", map[string]any{"L": lang, "P": p, "Errors": errs,
			"Title": p.title(lang)})
		return
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE support_policies SET title = ?, body = ?, updated_at = datetime('now') WHERE slug = ?`,
		p.Title, p.Body, p.Slug); err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/support/policies/"+p.Slug+"?saved=1", http.StatusSeeOther)
}

// loadPolicy reads the policy named in the path; false when there is no such policy.
func (s *Service) loadPolicy(r *http.Request) (policy, bool) {
	p := policy{Slug: r.PathValue("slug")}
	if !slices.Contains(policySlugs, p.Slug) {
		return p, false
	}
	err := s.DB.QueryRowContext(r.Context(), `SELECT title, body FROM support_policies WHERE slug = ?`, p.Slug).Scan(&p.Title, &p.Body)
	return p, err == nil
}

var policySlugs = []string{"returns", "shipping", "privacy", "terms"}
