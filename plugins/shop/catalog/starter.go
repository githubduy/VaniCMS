// The starter categories of a new Web Shop. The core announces the site type the owner chose; the shop makes its
// three categories once, when the Web Shop is chosen and no category exists yet.
package catalog

import (
	"context"
	"encoding/json"
)

// starterNames are the category names of a new Web Shop, by language. A language without a list gets English.
var starterNames = map[string][]string{
	"vi": {"Hàng mới về", "Bán chạy", "Khuyến mãi"},
	"en": {"New arrivals", "Best sellers", "On sale"},
}

// starterCategories handles the setup.variant action. It does nothing for other site types, or when a category exists.
func (s *Shop) starterCategories(payload json.RawMessage) (any, error) {
	var in struct {
		Variant string `json:"variant"`
		Lang    string `json:"lang"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	if in.Variant != "webshop" {
		return nil, nil
	}
	names := starterNames[in.Lang]
	if names == nil {
		names = starterNames["en"]
	}
	tx, err := s.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM shop_categories`).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, nil
	}
	for i, name := range names {
		if _, err := tx.Exec(`INSERT INTO shop_categories (name, slug, sort) VALUES (?, ?, ?)`, name, Slugify(name), i+1); err != nil {
			return nil, err
		}
	}
	return nil, tx.Commit()
}
