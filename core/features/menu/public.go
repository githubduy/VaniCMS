package menu

import (
	"context"
	"database/sql"

	"github.com/vanicms/vanicms/core/features/theme"
)

// Tree returns the public menu of one position. An entry whose page is no longer published is left out, together
// with the entries below it.
func Tree(ctx context.Context, db *sql.DB, position string) []theme.MenuNode {
	items, err := load(ctx, db, position)
	if err != nil {
		return nil
	}
	return publicNodes(newTree(items), 0)
}

// publicNodes turns the entries under parent into the nodes that a visitor sees.
func publicNodes(t *tree, parent int64) []theme.MenuNode {
	var out []theme.MenuNode
	for _, id := range t.kids[parent] {
		it := t.byID[id]
		if it.PageID != 0 && it.Status != "published" {
			continue
		}
		address := it.URL
		if it.PageID != 0 {
			address = "/" + it.Slug
		}
		out = append(out, theme.MenuNode{Label: it.Label, URL: address, Children: publicNodes(t, id)})
	}
	return out
}
