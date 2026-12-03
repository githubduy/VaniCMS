package catalog

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

// productJSON is a published product as the API shows it, with its variants and their stock.
type productJSON struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Slug        string        `json:"slug"`
	SKU         string        `json:"sku"`
	Unit        string        `json:"unit"`
	Category    string        `json:"category"`
	Description string        `json:"description"`
	Featured    bool          `json:"featured"`
	Price       Money         `json:"price"`      // the product's price before any sale
	SalePrice   *Money        `json:"sale_price"` // null when the product is not on sale
	From        Money         `json:"from"`       // the lowest price a customer pays
	Tiers       []tierJSON    `json:"tiers"`
	Variants    []variantJSON `json:"variants"`
	UpdatedAt   string        `json:"updated_at"`
}

type tierJSON struct {
	MinQty int64 `json:"min_qty"`
	Price  Money `json:"price"`
}

type variantJSON struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"product_id"`
	SKU       string `json:"sku"`
	Label     string `json:"label"`
	Price     Money  `json:"price"` // the variant's own price, or the product's
	Final     Money  `json:"final"` // what a customer pays for it
	Stock     *int64 `json:"stock"` // null when stock is not tracked
}

// productOf converts a loaded product; at is its updated_at as stored.
func productOf(p Product, cur, at string) productJSON {
	out := productJSON{ID: p.ID, Name: p.Name, Slug: p.Slug, SKU: p.SKU, Unit: p.Unit, Category: p.Category, Description: p.Description,
		Featured: p.Featured, Price: money(p.Price, cur), From: money(p.From, cur), UpdatedAt: apiTime(at),
		Tiers: []tierJSON{}, Variants: []variantJSON{}}
	if p.SalePrice.Valid {
		sale := money(p.SalePrice.Int64, cur)
		out.SalePrice = &sale
	}
	for _, t := range p.Tiers {
		out.Tiers = append(out.Tiers, tierJSON{MinQty: t.MinQty, Price: money(t.Price, cur)})
	}
	for _, v := range p.Variants {
		out.Variants = append(out.Variants, variantJSON{ID: v.ID, ProductID: p.ID, SKU: v.SKU, Label: v.Label,
			Price: money(v.Price, cur), Final: money(v.Final, cur), Stock: nullInt(v.Stock)})
	}
	return out
}

// apiListProducts serves GET /api/v1/products: the published products, oldest change first.
func (s *Shop) apiListProducts(w http.ResponseWriter, r *http.Request) {
	lp, bad := parseList(r)
	if bad != nil {
		writeResult(w, invalid(bad))
		return
	}
	ctx := r.Context()
	cond, args := pageWhere("p.updated_at", "p.id", lp)
	keys, next, err := listPage(ctx, s.DB, `SELECT p.id, p.updated_at FROM shop_products p WHERE p.status = 'published' AND `+cond+`
		ORDER BY p.updated_at, p.id LIMIT ?`, args, lp.limit, func(rows *sql.Rows) (keyed, keyed, error) {
		var k keyed
		err := rows.Scan(&k.id, &k.at)
		return k, k, err
	})
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	cur := s.StoreSettings(ctx).Currency
	out := make([]productJSON, 0, len(keys))
	for _, k := range keys {
		p, err := s.Get(ctx, k.id, "")
		if errors.Is(err, sql.ErrNoRows) { // removed since the page was read
			continue
		}
		if err != nil {
			apiFailed(w, r, err)
			return
		}
		out = append(out, productOf(p, cur, k.at))
	}
	writeResult(w, reply(http.StatusOK, listJSON(out, next)))
}

// apiGetProduct serves GET /api/v1/products/{id}: one published product.
func (s *Shop) apiGetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeResult(w, notFound("product"))
		return
	}
	ctx := r.Context()
	var at string
	err = s.DB.QueryRowContext(ctx, `SELECT updated_at FROM shop_products WHERE id = ? AND status = 'published'`, id).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		writeResult(w, notFound("product"))
		return
	}
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	p, err := s.Get(ctx, id, "")
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	writeResult(w, reply(http.StatusOK, productOf(p, s.StoreSettings(ctx).Currency, at)))
}
