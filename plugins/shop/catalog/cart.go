package catalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

const cartCookie = "vani_cart"

// Line is one cart or order line.
type Line struct {
	VariantID, ProductID int64
	Name, Slug           string
	Price                int64
	Qty                  int64
	Stock                sql.NullInt64
}

// Sub is price × qty.
func (l Line) Sub() int64 { return l.Price * l.Qty }

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

// cartID returns the hashed cart id from the cookie; create=true sets a new cookie when missing.
func cartID(w http.ResponseWriter, r *http.Request, create bool) string {
	if c, err := r.Cookie(cartCookie); err == nil && len(c.Value) == 32 {
		return hashToken(c.Value)
	}
	if !create {
		return ""
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: cartCookie, Value: tok, Path: "/shop", MaxAge: 30 * 86400, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: sdk.IsHTTPS(r)})
	return hashToken(tok)
}

// Lines loads the cart with current names and prices (the effective price: sale price when set).
func (s *Shop) Lines(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, cart string) ([]Line, error) {
	rows, err := q.QueryContext(ctx, `SELECT v.id, p.id, p.name || CASE WHEN v.label <> '' THEN ' — ' || v.label ELSE '' END, p.slug,
		`+finalPrice+`, i.qty, `+ownStock+`
		FROM shop_cart_items i JOIN shop_variants v ON v.id = i.variant_id JOIN shop_products p ON p.id = v.product_id
		WHERE i.cart = ? AND p.status = 'published' ORDER BY p.name, v.id`, cart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Line
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.VariantID, &l.ProductID, &l.Name, &l.Slug, &l.Price, &l.Qty, &l.Stock); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out))
	for _, l := range out {
		ids = append(ids, l.ProductID)
	}
	tiers, err := loadTiers(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	applyTiers(out, tiers)
	return out, nil
}

func total(lines []Line) int64 {
	var t int64
	for _, l := range lines {
		t += l.Sub()
	}
	return t
}

func (s *Shop) cartAdd(w http.ResponseWriter, r *http.Request) {
	vid, _ := strconv.ParseInt(r.FormValue("variant"), 10, 64)
	qty, _ := strconv.ParseInt(r.FormValue("qty"), 10, 64)
	if qty < 1 {
		qty = 1
	}
	if qty > 99 {
		qty = 99
	}
	var ok int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE v.id = ? AND p.status = 'published'`, vid).Scan(&ok)
	if ok == 0 {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}
	cart := cartID(w, r, true)
	ctx := r.Context()
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO shop_carts (token_hash) VALUES (?) ON CONFLICT(token_hash) DO UPDATE SET updated_at = datetime('now')`, cart)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO shop_cart_items (cart, variant_id, qty) VALUES (?, ?, ?)
		ON CONFLICT(cart, variant_id) DO UPDATE SET qty = MIN(qty + excluded.qty, 99)`, cart, vid, qty); err != nil {
		http.Error(w, "Could not add to cart", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/shop/cart", http.StatusSeeOther)
}

func (s *Shop) cartUpdate(w http.ResponseWriter, r *http.Request) {
	cart := cartID(w, r, false)
	if cart == "" {
		http.Redirect(w, r, "/shop/cart", http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	for k, v := range r.PostForm {
		id, ok := strings.CutPrefix(k, "qty_")
		if !ok {
			continue
		}
		vid, _ := strconv.ParseInt(id, 10, 64)
		qty, _ := strconv.ParseInt(v[0], 10, 64)
		if qty <= 0 {
			_, _ = s.DB.ExecContext(r.Context(), `DELETE FROM shop_cart_items WHERE cart = ? AND variant_id = ?`, cart, vid)
		} else {
			_, _ = s.DB.ExecContext(r.Context(), `UPDATE shop_cart_items SET qty = ? WHERE cart = ? AND variant_id = ?`, min(qty, 99), cart, vid)
		}
	}
	http.Redirect(w, r, "/shop/cart", http.StatusSeeOther)
}

func (s *Shop) cartPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var lines []Line
	if cart := cartID(w, r, false); cart != "" {
		lines, _ = s.Lines(ctx, s.DB, cart)
	}
	st := s.StoreSettings(ctx)
	pr, _ := priceOrder(total(lines), nil, st, today()) // shipping is an estimate here; the coupon is applied at checkout
	page(w, r, http.StatusOK, "cart", map[string]any{"Lines": lines, "Total": pr.Total, "Pricing": pr, "Cur": s.CurrencyFor(r), "S": st},
		sdk.Page{Title: "shop.cart.title", NoIndex: true, Section: s.shopSection(r.Context())})
}
