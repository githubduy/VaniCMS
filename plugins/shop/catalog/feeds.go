package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Index lists published products for sitemap.xml, llms.txt and feed.json.
func (s *Shop) Index(ctx context.Context) ([]sdk.Entry, error) {
	list, err := s.List(ctx, true)
	if err != nil {
		return nil, err
	}
	cur := s.Currency(ctx)
	out := []sdk.Entry{{URL: "/shop", Title: "Shop", Section: "Shop", Summary: fmt.Sprintf("All %d products", len(list))}}
	for _, p := range list {
		var updated string
		_ = s.DB.QueryRowContext(ctx, `SELECT updated_at FROM shop_products WHERE id = ?`, p.ID).Scan(&updated)
		t, _ := time.Parse("2006-01-02 15:04:05", updated)
		out = append(out, sdk.Entry{URL: "/shop/" + p.Slug, Title: p.Name, Section: "Products", Feed: true, Updated: t,
			Summary: strings.TrimSpace(cur.Format(effective(p)) + ". " + p.Description)})
	}
	return out, nil
}

// productsJSON is a machine-readable catalogue for AI assistants and comparison tools.
func (s *Shop) productsJSON(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.List(ctx, true)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	cur := s.Currency(ctx)
	type item struct {
		Name     string   `json:"name"`
		URL      string   `json:"url"`
		Price    int64    `json:"price"` // minor units of currency
		Display  string   `json:"price_display"`
		Currency string   `json:"currency"`
		Category string   `json:"category,omitempty"`
		Images   []string `json:"images,omitempty"`
		Options  []Option `json:"options,omitempty"`
	}
	out := []item{}
	for _, p := range list {
		it := item{Name: p.Name, URL: "/shop/" + p.Slug, Price: effective(p), Display: cur.Format(effective(p)),
			Currency: cur.Code, Category: p.Category, Options: p.Options}
		for _, im := range p.Images {
			it.Images = append(it.Images, im.URL)
		}
		out = append(out, it)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"currency": cur.Code, "products": out})
}
