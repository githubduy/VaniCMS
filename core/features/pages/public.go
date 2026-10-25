package pages

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"net/http"
	"time"

	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Register adds the editor and the public address. A literal route such as /shop is more specific than /{slug},
// so it keeps its own path.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/pages", s.list)
	m.HandleFunc("GET /admin/pages/new", s.newPage)
	m.HandleFunc("POST /admin/pages", s.submitNew)
	m.HandleFunc("GET /admin/pages/{id}", s.edit)
	m.HandleFunc("GET /admin/pages/{id}/preview", s.preview)
	m.HandleFunc("GET /admin/pages/{id}/delete", s.confirmDelete)
	m.HandleFunc("POST /admin/pages/{id}/delete", s.remove)
	m.HandleFunc("POST /admin/pages/{id}", s.submitEdit)
	m.HandleFunc("GET /{slug}", s.public)
}

// public shows a published page with its title, blocks, description and JSON-LD. The core serves the Markdown
// version when the address ends in .md.
func (s *Service) public(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := s.published(ctx, r.PathValue("slug"))
	if errors.Is(err, sql.ErrNoRows) {
		s.notFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "could not load page", http.StatusInternalServerError)
		return
	}
	photos := library{ctx: ctx, db: s.DB}
	desc := p.Summary
	if desc == "" {
		desc = blocks.Description(p.Blocks, 160)
	}
	s.Theme.Write(w, r, sdk.Page{
		Title:       p.Title,
		Description: desc,
		Body:        "<h1>" + html.EscapeString(p.Title) + "</h1>\n" + blocks.HTML(p.Blocks, photos),
		Markdown:    "# " + p.Title + "\n\n" + blocks.Markdown(p.Blocks, photos),
		JSONLD:      []any{map[string]any{"@context": "https://schema.org", "@type": "WebPage", "name": p.Title, "description": desc}},
	})
}

// notFound shows the themed "not found" page in the visitor's language.
func (s *Service) notFound(w http.ResponseWriter, r *http.Request) {
	lang := web.Locale(r)
	s.Theme.Write(w, r, sdk.Page{Status: http.StatusNotFound, Title: i18n.T(lang, "pages.notfound.title"), NoIndex: true,
		Body: "<h1>" + i18n.T(lang, "pages.notfound.title") + "</h1><p>" + i18n.T(lang, "pages.notfound.body") + "</p>"})
}

// Index lists the published pages for sitemap.xml and llms.txt. The description is the summary, or the start of the
// text when there is no summary.
func Index(ctx context.Context, db *sql.DB) []sdk.Entry {
	rows, err := db.QueryContext(ctx, `SELECT slug, title, summary, blocks, updated_at FROM content WHERE type = ? AND status = ? ORDER BY updated_at DESC`, kind, Published)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []sdk.Entry
	for rows.Next() {
		var slug, title, summary, raw, updated string
		if err := rows.Scan(&slug, &title, &summary, &raw, &updated); err != nil {
			continue
		}
		list, _ := blocks.Parse(raw)
		if summary == "" {
			summary = blocks.Description(list, 160)
		}
		at, _ := time.Parse(timeLayout, updated)
		out = append(out, sdk.Entry{URL: "/" + slug, Title: title, Summary: summary, Updated: at})
	}
	return out
}
