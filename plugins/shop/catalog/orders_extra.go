package catalog

import (
	"net/http"
	"strconv"
	"strings"
)

// Staff notes on an order and duplicating a product, the two admin actions added after the first shop release.

// adminOrderNote saves the private note of an order. The customer never sees it.
func (s *Shop) adminOrderNote(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	note := strings.TrimSpace(r.FormValue("note"))
	if len([]rune(note)) > 1000 {
		http.Error(w, "The note is too long", http.StatusUnprocessableEntity)
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE shop_orders SET staff_note = ?, updated_at = datetime('now') WHERE id = ?`, note, id)
	if err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/admin/shop/orders/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// adminDuplicate copies a product as a draft: its name, text, category, price, sale price, stock, options and photos.
// Variant SKUs and per-size prices or stock are not copied, so the copy never clashes with the original.
func (s *Shop) adminDuplicate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p, err := s.Get(ctx, id, "")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// The copy gets no product code: a code names one product, and the owner sets the copy's own.
	in := Input{Name: p.Name + " (copy)", Description: p.Description, Category: p.Category, Status: "draft",
		Price: p.Price, Options: p.Options, Unit: p.Unit, Specs: p.Specs, Tiers: p.Tiers}
	if p.SalePrice.Valid {
		v := p.SalePrice.Int64
		in.SalePrice = &v
	}
	if p.Stock.Valid {
		v := p.Stock.Int64
		in.Stock = &v
	}
	for _, img := range p.Images {
		in.MediaIDs = append(in.MediaIDs, img.MediaID)
	}
	newID, err := s.Save(ctx, 0, in)
	if err != nil {
		http.Error(w, "Could not copy the product", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/products/"+strconv.FormatInt(newID, 10)+"?saved=1", http.StatusSeeOther)
}
