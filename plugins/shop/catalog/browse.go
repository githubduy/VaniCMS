// Browsing the shop: categories, search and the order of a product list. Files: browse.go (data), public.go (pages).
package catalog

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// sortOptions are the orders a shopper can choose, in the order the select shows them. "new" is the default.
var sortOptions = []string{"new", "price-asc", "price-desc", "name"}

// searchLimit caps the text of a search, in characters.
const searchLimit = 100

// Category is a category with the number of published products in it.
type Category struct {
	Slug, Name string
	Count      int
}

// Categories lists the categories that have published products, in the order the owner set.
func (s *Shop) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.slug, c.name, COUNT(p.id) FROM shop_categories c
		JOIN shop_products p ON p.category_id = c.id AND p.status = 'published'
		GROUP BY c.id ORDER BY c.sort, c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.Slug, &c.Name, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// categoryName returns the name of the category with the slug; sql.ErrNoRows if there is none.
func (s *Shop) categoryName(ctx context.Context, slug string) (string, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `SELECT name FROM shop_categories WHERE slug = ?`, slug).Scan(&name)
	return name, err
}

// Search returns the published products whose name, description or SKU contains the text, newest first. The match
// ignores capitals for every letter, accents included, which SQLite's LIKE does not do for Vietnamese.
func (s *Shop) Search(ctx context.Context, text string) ([]Product, error) {
	if runes := []rune(text); len(runes) > searchLimit {
		text = string(runes[:searchLimit])
	}
	needle := strings.ToLower(strings.TrimSpace(text))
	if needle == "" {
		return nil, nil
	}
	all, err := s.List(ctx, true)
	if err != nil {
		return nil, err
	}
	bySKU, err := s.skuMatches(ctx, needle)
	if err != nil {
		return nil, err
	}
	// A product whose own SKU equals the text comes first, so a part number finds its product at the top. The rest keep
	// the newest-first order.
	var exact, out []Product
	for _, p := range all {
		if strings.EqualFold(strings.TrimSpace(p.SKU), needle) {
			exact = append(exact, p)
			continue
		}
		if strings.Contains(strings.ToLower(p.SKU), needle) || strings.Contains(strings.ToLower(p.Name), needle) || strings.Contains(strings.ToLower(p.Description), needle) || bySKU[p.ID] {
			out = append(out, p)
		}
	}
	return append(exact, out...), nil
}

// skuMatches returns the products that have a variant whose SKU contains the text.
func (s *Shop) skuMatches(ctx context.Context, needle string) (map[int64]bool, error) {
	likeEscaper := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT product_id FROM shop_variants WHERE sku <> '' AND sku LIKE ? ESCAPE '\'`,
		"%"+likeEscaper.Replace(needle)+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// sortProducts puts a product list in the order the shopper chose. An unknown order keeps the newest first.
func sortProducts(list []Product, how string) {
	if how == "" || how == "new" { // featured products lead the newest-first order
		sort.SliceStable(list, func(i, j int) bool { return list[i].Featured && !list[j].Featured })
	}
	switch how {
	case "price-asc":
		sort.SliceStable(list, func(i, j int) bool { return list[i].From < list[j].From })
	case "price-desc":
		sort.SliceStable(list, func(i, j int) bool { return list[i].From > list[j].From })
	case "name":
		sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	}
}

// shopNotFound answers with the storefront's not-found page.
func shopNotFound(w http.ResponseWriter, r *http.Request) {
	sdk.WritePage(w, sdk.Page{Status: http.StatusNotFound, Title: "Not found", NoIndex: true,
		Body: "<h1>" + T(sdk.Locale(r), "shop.notfound") + `</h1><p><a href="/shop">` + T(sdk.Locale(r), "shop.backtoshop") + `</a></p>`})
}
