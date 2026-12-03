package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Limits of an API order. They match the cart: 99 pieces a line, and at most 100 lines.
const (
	apiMaxLines = 100
	apiMaxQty   = 9999
)

// orderJSON is an order as the API shows it. The customer's order-link token and the staff note stay private.
type orderJSON struct {
	Code      string          `json:"code"`
	Status    string          `json:"status"`
	Payment   string          `json:"payment"`
	Customer  customerJSON    `json:"customer"`
	Note      string          `json:"note"`
	Coupon    string          `json:"coupon"`
	Lines     []orderLineJSON `json:"lines"`
	Subtotal  Money           `json:"subtotal"`
	Discount  Money           `json:"discount"`
	Shipping  Money           `json:"shipping"`
	Total     Money           `json:"total"`
	PaidAt    *string         `json:"paid_at"` // null until the payment is confirmed
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
}

type customerJSON struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

type orderLineJSON struct {
	VariantID int64  `json:"variant_id"`
	Name      string `json:"name"`
	Price     Money  `json:"price"` // per piece, as it was when ordered
	Qty       int64  `json:"qty"`
	Subtotal  Money  `json:"subtotal"`
}

// orderOf converts an order; created and updated are its stored times.
func orderOf(o Order, created, updated string) orderJSON {
	cur := o.Currency
	out := orderJSON{Code: o.Code, Status: o.Status, Payment: o.Payment, Coupon: o.Coupon, Note: o.Note,
		Customer: customerJSON{Name: o.Name, Phone: o.Phone, Address: o.Address}, Lines: []orderLineJSON{},
		Discount: money(o.Discount, cur), Shipping: money(o.Shipping, cur), Total: money(o.Total, cur),
		CreatedAt: apiTime(created), UpdatedAt: apiTime(updated)}
	var subtotal int64
	for _, l := range o.Lines {
		subtotal += l.Price * l.Qty
		out.Lines = append(out.Lines, orderLineJSON{VariantID: l.VariantID, Name: l.Name, Price: money(l.Price, cur), Qty: l.Qty,
			Subtotal: money(l.Price*l.Qty, cur)})
	}
	out.Subtotal = money(subtotal, cur)
	if o.PaidAt != "" {
		paid := apiTime(o.PaidAt)
		out.PaidAt = &paid
	}
	return out
}

// apiListOrders serves GET /api/v1/orders: the orders, oldest change first.
func (s *Shop) apiListOrders(w http.ResponseWriter, r *http.Request) {
	lp, bad := parseList(r)
	if bad != nil {
		writeResult(w, invalid(bad))
		return
	}
	ctx := r.Context()
	cond, args := pageWhere("o.updated_at", "o.id", lp)
	keys, next, err := listPage(ctx, s.DB, `SELECT o.id, o.updated_at FROM shop_orders o WHERE `+cond+` ORDER BY o.updated_at, o.id LIMIT ?`,
		args, lp.limit, func(rows *sql.Rows) (keyed, keyed, error) {
			var k keyed
			err := rows.Scan(&k.id, &k.at)
			return k, k, err
		})
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	out := make([]orderJSON, 0, len(keys))
	for _, k := range keys {
		o, err := s.loadOrder(ctx, `id = ?`, k.id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			apiFailed(w, r, err)
			return
		}
		out = append(out, orderOf(o, o.Created, k.at))
	}
	writeResult(w, reply(http.StatusOK, listJSON(out, next)))
}

// apiGetOrder serves GET /api/v1/orders/{code}.
func (s *Shop) apiGetOrder(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	o, err := s.loadOrder(ctx, `code = ?`, r.PathValue("code"))
	if errors.Is(err, sql.ErrNoRows) {
		writeResult(w, notFound("order"))
		return
	}
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	var updated string
	if err := s.DB.QueryRowContext(ctx, `SELECT updated_at FROM shop_orders WHERE id = ?`, o.ID).Scan(&updated); err != nil {
		apiFailed(w, r, err)
		return
	}
	writeResult(w, reply(http.StatusOK, orderOf(o, o.Created, updated)))
}

// apiCreateOrder serves POST /api/v1/orders. The order is placed by placeLines, the same code as an online checkout:
// it takes the stock, copies the prices and announces order.created once the order is saved.
func (s *Shop) apiCreateOrder(w http.ResponseWriter, r *http.Request) {
	// The settings are read before the transaction opens, as in placeOrder.
	st := s.StoreSettings(r.Context())
	s.idempotent(w, r, func(ctx context.Context, tx *sql.Tx, body []byte) (apiResult, error) {
		return s.placeAPIOrder(ctx, tx, body, st)
	})
}

// placeAPIOrder checks the body and places the order inside tx. Refusals are returned as answers, not as errors.
func (s *Shop) placeAPIOrder(ctx context.Context, tx *sql.Tx, body []byte, st Store) (apiResult, error) {
	var in struct {
		Name    string `json:"name"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
		Note    string `json:"note"`
		Payment string `json:"payment"`
		Coupon  string `json:"coupon"`
		Lines   []struct {
			VariantID int64 `json:"variant_id"`
			Qty       int64 `json:"qty"`
		} `json:"lines"`
	}
	if err := decodeBody(body, &in); err != nil {
		return failure(http.StatusBadRequest, "invalid_json", err.Error()), nil
	}
	name, phone, address := strings.TrimSpace(in.Name), strings.TrimSpace(in.Phone), strings.TrimSpace(in.Address)
	fields := map[string]string{}
	if name == "" || len(name) > 120 {
		fields["name"] = "is required, at most 120 bytes"
	}
	if n := digitCount(phone); n < 8 || n > 15 {
		fields["phone"] = "must have 8 to 15 digits"
	}
	if address == "" || len(address) > 400 {
		fields["address"] = "is required, at most 400 bytes"
	}
	if len(in.Note) > 1000 {
		fields["note"] = "is at most 1000 bytes"
	}
	if in.Payment != "cod" && in.Payment != "bank" && in.Payment != "message" {
		fields["payment"] = "must be cod, bank or message"
	}
	if len(in.Lines) == 0 || len(in.Lines) > apiMaxLines {
		fields["lines"] = fmt.Sprintf("needs 1 to %d lines", apiMaxLines)
	}
	// The same variant on two lines is one line with both quantities.
	qty := map[int64]int64{}
	var order []int64
	for i, l := range in.Lines {
		if l.VariantID <= 0 {
			fields[fmt.Sprintf("lines[%d].variant_id", i)] = "is required"
		}
		if l.Qty < 1 || l.Qty > apiMaxQty {
			fields[fmt.Sprintf("lines[%d].qty", i)] = fmt.Sprintf("must be 1 to %d", apiMaxQty)
		}
		if _, seen := qty[l.VariantID]; !seen {
			order = append(order, l.VariantID)
		}
		qty[l.VariantID] += l.Qty
	}
	if len(fields) > 0 {
		return invalid(fields), nil
	}

	lines := make([]Line, 0, len(order))
	var productIDs []int64
	for _, vid := range order {
		l, err := variantLine(ctx, tx, vid, qty[vid])
		if errors.Is(err, sql.ErrNoRows) {
			return invalid(map[string]string{"lines": fmt.Sprintf("variant %d does not exist or is not on sale", vid)}), nil
		}
		if err != nil {
			return apiResult{}, err
		}
		lines = append(lines, l)
		productIDs = append(productIDs, l.ProductID)
	}
	tiers, err := loadTiers(ctx, tx, productIDs)
	if err != nil {
		return apiResult{}, err
	}
	applyTiers(lines, tiers)

	var alerts []lowStockAlert
	o, err := placeLines(ctx, tx, lines, Order{Name: name, Phone: phone, Address: address, Note: strings.TrimSpace(in.Note),
		Payment: in.Payment, Currency: st.Currency, Coupon: strings.TrimSpace(in.Coupon)}, st, &alerts)
	switch {
	case errors.Is(err, errStock):
		return failure(http.StatusConflict, "out_of_stock", err.Error()), nil
	case couponError(err) != "":
		return invalid(map[string]string{"coupon": err.Error()}), nil
	case err != nil:
		return apiResult{}, err
	}
	var created, updated string
	if err := tx.QueryRowContext(ctx, `SELECT status, created_at, updated_at, paid_at FROM shop_orders WHERE id = ?`, o.ID).
		Scan(&o.Status, &created, &updated, &o.PaidAt); err != nil {
		return apiResult{}, err
	}
	res := reply(http.StatusCreated, orderOf(o, created, updated))
	res.after = func() {
		s.announce(o)
		s.announceLow(alerts)
	}
	return res, nil
}

// variantLine reads one published variant as an order line: its current price, with the stock it has.
func variantLine(ctx context.Context, tx *sql.Tx, variantID, qty int64) (Line, error) {
	var l Line
	err := tx.QueryRowContext(ctx, `SELECT v.id, p.id, p.name || CASE WHEN v.label <> '' THEN ' — ' || v.label ELSE '' END, p.slug,
		`+finalPrice+`, `+ownStock+`
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE v.id = ? AND p.status = 'published'`, variantID).Scan(&l.VariantID, &l.ProductID, &l.Name, &l.Slug, &l.Price, &l.Stock)
	l.Qty = qty
	return l, err
}
