// The starter of a new Web Shop: an about page, a contact page and a header menu that links to the shop and to both
// pages. The owner edits all of it in the editor. Visitors see it once the store is published.
package setup

import (
	"context"
	"database/sql"
	"time"

	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/sdk"
)

// starter writes the starter pages and menu in one transaction, in the language of the setup.
func (s *Wizard) starter(ctx context.Context, lang string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	aboutID, err := addStarterPage(ctx, tx, lang, "starter.about", now)
	if err != nil {
		return err
	}
	contactID, err := addStarterPage(ctx, tx, lang, "starter.contact", now)
	if err != nil {
		return err
	}
	items := []struct {
		label string
		page  int64
		url   string
	}{
		{i18n.T(lang, "starter.menu.shop"), 0, "/shop"},
		{i18n.T(lang, "starter.menu.about"), aboutID, ""},
		{i18n.T(lang, "starter.menu.contact"), contactID, ""},
	}
	for i, it := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO menu_items (position, parent_id, sort, label, page_id, url, created_at)
			VALUES ('header', 0, ?, ?, ?, ?, ?)`, i+1, it.label, it.page, it.url, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addStarterPage writes one published page: a heading and a text, both from the translations under key.
func addStarterPage(ctx context.Context, tx *sql.Tx, lang, key, now string) (int64, error) {
	title := i18n.T(lang, key+".title")
	list := blocks.Encode([]blocks.Block{
		{"type": "heading", "level": "2", "text": title},
		{"type": "paragraph", "text": i18n.T(lang, key+".text")},
	})
	res, err := tx.ExecContext(ctx, `INSERT INTO content (type, slug, title, summary, blocks, status, created_at, updated_at)
		VALUES ('page', ?, ?, '', ?, 'published', ?, ?)`, sdk.Slugify(title), title, list, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
