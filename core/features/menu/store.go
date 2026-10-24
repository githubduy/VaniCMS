package menu

import (
	"context"
	"database/sql"
)

// validPosition reports whether a name is one of the two menus.
func validPosition(p string) bool { return p == "header" || p == "footer" }

// load reads one menu with the address and status of each linked page.
func load(ctx context.Context, db *sql.DB, position string) ([]Item, error) {
	rows, err := db.QueryContext(ctx, `SELECT m.id, m.parent_id, m.sort, m.label, m.page_id, m.url, COALESCE(c.slug, ''), COALESCE(c.status, '')
		FROM menu_items m LEFT JOIN content c ON c.id = m.page_id AND c.type = 'page'
		WHERE m.position = ?`, position)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Parent, &it.Sort, &it.Label, &it.PageID, &it.URL, &it.Slug, &it.Status); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// positionOf returns the menu an entry belongs to, or "" when there is no such entry.
func positionOf(ctx context.Context, db *sql.DB, id int64) string {
	var p string
	_ = db.QueryRowContext(ctx, `SELECT position FROM menu_items WHERE id = ?`, id).Scan(&p)
	return p
}

// save writes the arrangement and deletes the removed entries, in one transaction.
func save(ctx context.Context, db *sql.DB, placements []placement, removed []int64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range placements {
		if _, err := tx.ExecContext(ctx, `UPDATE menu_items SET parent_id = ?, sort = ? WHERE id = ?`, p.Parent, p.Sort, p.ID); err != nil {
			return err
		}
	}
	for _, id := range removed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM menu_items WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// insert adds an entry after the last sibling. The caller then saves the arrangement, which renumbers the entries.
func insert(ctx context.Context, db *sql.DB, position string, parent int64, label string, pageID int64, address string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO menu_items (position, parent_id, sort, label, page_id, url)
		VALUES (?, ?, (SELECT COALESCE(MAX(sort), 0) + 1 FROM menu_items WHERE position = ? AND parent_id = ?), ?, ?, ?)`,
		position, parent, position, parent, label, pageID, address)
	return err
}

// isPublishedPage reports whether a page exists and is published, so that a menu may link to it.
func isPublishedPage(ctx context.Context, db *sql.DB, id int64) bool {
	var n int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM content WHERE id = ? AND type = 'page' AND status = 'published'`, id).Scan(&n)
	return n == 1
}

// pageChoice is a published page that a menu entry can link to.
type pageChoice struct {
	ID    int64
	Title string
	Slug  string
}

// publishedPages lists the pages a menu entry can link to, by title.
func publishedPages(ctx context.Context, db *sql.DB) ([]pageChoice, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, title, slug FROM content WHERE type = 'page' AND status = 'published' ORDER BY title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pageChoice
	for rows.Next() {
		var p pageChoice
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
