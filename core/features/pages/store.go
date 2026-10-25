// Package pages is the page editor and the public address of pages. A page is a row of the content table: a title,
// an optional description and a list of blocks. A published page opens at /{slug}; a draft stays with the owner.
// Files: store.go (rows, addresses, saving), public.go (routes, public pages, sitemap entries), admin.go (the editor),
// photos.go (the media library as the blocks see it).
package pages

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/features/theme"
	"github.com/vanicms/vanicms/sdk"
)

const (
	kind       = "page" // content type of pages in the content table
	timeLayout = "2006-01-02 15:04:05"
	maxTitle   = 200
	maxSummary = 300
	maxSlug    = 120 // longest address, in characters
	maxBase    = 100 // longest address made from a title; a number follows it when the title repeats
	maxTries   = 50  // numbers tried after a title before giving up

	// Draft and Published are the two statuses a page can have.
	Draft     = "draft"
	Published = "published"
)

// reserved addresses belong to the core or to a plugin, so no page may take them.
var reserved = map[string]bool{"admin": true, "assets": true, "healthz": true, "index": true, "language": true,
	"login": true, "logout": true, "setup": true, "shop": true, "theme": true, "uploads": true}

// Hooks is what the pages need from the plugins: filters that may change a value, and actions that announce an event.
type Hooks interface {
	Filter(ctx context.Context, name, value string) string
	Act(name string, payload map[string]any)
}

// Service serves the page editor and the public pages.
type Service struct {
	DB    *sql.DB
	Theme *theme.Engine
	Hooks Hooks
}

// row is a page as stored.
type row struct {
	ID      int64
	Slug    string
	Title   string
	Summary string
	Status  string
	Blocks  []blocks.Block
	Updated time.Time
}

// find returns a page by id, whatever its status.
func (s *Service) find(ctx context.Context, id int64) (row, error) {
	return s.one(ctx, `SELECT id, slug, title, summary, status, blocks, updated_at FROM content WHERE type = ? AND id = ?`, kind, id)
}

// published returns a published page by its address.
func (s *Service) published(ctx context.Context, slug string) (row, error) {
	return s.one(ctx, `SELECT id, slug, title, summary, status, blocks, updated_at FROM content WHERE type = ? AND slug = ? AND status = ?`, kind, slug, Published)
}

// one reads the single page a query returns.
func (s *Service) one(ctx context.Context, query string, args ...any) (row, error) {
	var p row
	var raw, updated string
	err := s.DB.QueryRowContext(ctx, query, args...).Scan(&p.ID, &p.Slug, &p.Title, &p.Summary, &p.Status, &raw, &updated)
	if err != nil {
		return row{}, err
	}
	if p.Blocks, err = blocks.Parse(raw); err != nil {
		return row{}, err
	}
	p.Updated, _ = time.Parse(timeLayout, updated)
	return p, nil
}

// listRow is one line of the owner's page list.
type listRow struct {
	ID      int64
	Slug    string
	Title   string
	Status  string
	Updated string
}

// all lists every page, most recently changed first.
func (s *Service) all(ctx context.Context) ([]listRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, slug, title, status, updated_at FROM content WHERE type = ? ORDER BY updated_at DESC, id DESC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []listRow
	for rows.Next() {
		var l listRow
		var updated string
		if err := rows.Scan(&l.ID, &l.Slug, &l.Title, &l.Status, &updated); err != nil {
			return nil, err
		}
		l.Updated = updated
		out = append(out, l)
	}
	return out, rows.Err()
}

// address returns the address of a page: the one the owner typed, or one made from the title. A typed address that
// another page or the system uses is refused; an address made from a title gets a number instead. On a mistake it
// returns the message key.
func (s *Service) address(ctx context.Context, id int64, typed, title string) (string, string) {
	if strings.TrimSpace(typed) != "" {
		slug := sdk.Slugify(typed)
		switch {
		case len(slug) > maxSlug:
			return "", "pages.error.slug"
		case reserved[slug]:
			return "", "pages.error.slug_reserved"
		case s.taken(ctx, id, slug):
			return "", "pages.error.slug_taken"
		}
		return slug, ""
	}
	base := sdk.Slugify(title)
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	for n := 1; n <= maxTries; n++ {
		slug := base
		if n > 1 {
			slug += "-" + strconv.Itoa(n)
		}
		if !reserved[slug] && !s.taken(ctx, id, slug) {
			return slug, ""
		}
	}
	return "", "pages.error.slug_taken"
}

// taken reports whether another page already has the address. A failed lookup counts as taken.
func (s *Service) taken(ctx context.Context, id int64, slug string) bool {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM content WHERE type = ? AND slug = ? AND id <> ?`, kind, slug, id).Scan(&n)
	return err != nil || n > 0
}

// save stores a page and records the photos its blocks show, with an audit entry, in one transaction.
func (s *Service) save(ctx context.Context, userID int64, p *row) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(timeLayout)
	list := blocks.Encode(p.Blocks)
	if p.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO content (type, slug, title, summary, blocks, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			kind, p.Slug, p.Title, p.Summary, list, p.Status, now, now)
		if err != nil {
			return err
		}
		if p.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, `UPDATE content SET slug = ?, title = ?, summary = ?, blocks = ?, status = ?, updated_at = ? WHERE id = ?`,
		p.Slug, p.Title, p.Summary, list, p.Status, now, p.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_usage WHERE owner = 'page' AND entity_id = ?`, p.ID); err != nil {
		return err
	}
	for _, id := range blocks.PhotoIDs(p.Blocks) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_usage (media_id, owner, entity_id) VALUES (?, 'page', ?)`, id, p.ID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'page.saved', 'content', ?, ?)`,
		userID, p.ID, p.Slug+" "+p.Status); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.Hooks != nil {
		s.Hooks.Act("page.saved", map[string]any{"id": p.ID, "slug": p.Slug, "status": p.Status})
	}
	return nil
}
