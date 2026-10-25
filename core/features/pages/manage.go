// Managing a page: the editor's preview of the saved page, and the deletion of a page together with the menu links
// and photo links that point to it.
package pages

import (
	"context"
	"fmt"
	"html"
	"net/http"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// preview shows the saved page to the editor, whatever its status. A note above it says it is a preview, and the
// page is not indexed. Visitors cannot open it: the route is under the admin.
func (s *Service) preview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.find(r.Context(), id)
	if err != nil {
		loadFailed(w, r, err)
		return
	}
	title := s.title(r.Context(), p)
	note := `<p class="hint">` + html.EscapeString(i18n.T(web.Locale(r), "pages.preview.banner")) + `</p>`
	s.Theme.Write(w, r, sdk.Page{
		Title:   title,
		NoIndex: true,
		Body:    note + "\n<h1>" + html.EscapeString(title) + "</h1>\n" + blocks.HTML(p.Blocks, library{ctx: r.Context(), db: s.DB}),
	})
}

// confirmDelete asks the editor to confirm before a page is deleted.
func (s *Service) confirmDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.find(r.Context(), id)
	if err != nil {
		loadFailed(w, r, err)
		return
	}
	web.Render(w, r, http.StatusOK, "page_delete.html", map[string]any{"Title": "pages.delete.title", "Name": p.Title,
		"Action": fmt.Sprintf("/admin/pages/%d/delete", id), "Back": fmt.Sprintf("/admin/pages/%d", id)})
}

// remove deletes a page after the editor confirmed it.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.find(r.Context(), id)
	if err != nil {
		loadFailed(w, r, err)
		return
	}
	if err := s.deletePage(r.Context(), auth.UserID(r, s.DB), p); err != nil {
		http.Error(w, "could not delete the page", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/pages?deleted=1", http.StatusSeeOther)
}

// deletePage removes a page in one transaction: its photo links, the menu entries that point to it and the entries
// under them, and the page itself. The audit log keeps a note of it.
func (s *Service) deletePage(ctx context.Context, userID int64, p row) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_usage WHERE owner = 'page' AND entity_id = ?`, p.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `WITH RECURSIVE gone(id) AS (
		SELECT id FROM menu_items WHERE page_id = ?
		UNION SELECT m.id FROM menu_items m JOIN gone g ON m.parent_id = g.id)
		DELETE FROM menu_items WHERE id IN (SELECT id FROM gone)`, p.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM content WHERE type = ? AND id = ?`, kind, p.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'page.deleted', 'content', ?, ?)`,
		userID, p.ID, p.Slug); err != nil {
		return err
	}
	return tx.Commit()
}
