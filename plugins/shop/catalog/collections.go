// The collections page of a Web Shop: one card per category, with the photo of its first product that has one, the
// number of published products and a link to the category. A category without a photo shows the product code.
// Categories keep the owner's order.
package catalog

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// collection is one card of the collections page.
type collection struct {
	Slug, Name string
	Count      int
	Thumb      string // photo of the first product of the category that has one; "" if none
	Code       string // product code of the first product, shown when there is no photo
}

// collections builds one card per category that has published products.
func (s *Shop) collections(ctx context.Context) ([]collection, error) {
	cats, err := s.Categories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]collection, 0, len(cats))
	for _, c := range cats {
		list, err := s.query(ctx, true, `c.slug = ?`, c.Slug)
		if err != nil {
			return nil, err
		}
		col := collection{Slug: c.Slug, Name: c.Name, Count: c.Count}
		for _, p := range list {
			if col.Code == "" {
				col.Code = p.SKU
			}
			if len(p.Images) > 0 {
				col.Thumb = p.Images[0].Thumb
				break
			}
		}
		out = append(out, col)
	}
	return out, nil
}

// publicCollections lists the collections of the shop.
func (s *Shop) publicCollections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.collections(ctx)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	heading := T(sdk.Locale(r), "shop.collections.title")
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", heading)
	for _, c := range list {
		fmt.Fprintf(&md, "- [%s](/shop/category/%s) — %d\n", c.Name, c.Slug, c.Count)
	}
	page(w, r, http.StatusOK, "shop_collections", map[string]any{"Collections": list, "Heading": heading},
		sdk.Page{Title: heading, Description: TN(sdk.Locale(r), "shop.count.collections", len(list)), Markdown: md.String(), Section: s.shopSection(ctx)})
}
