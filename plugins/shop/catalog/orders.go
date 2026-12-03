package catalog

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/vanicms/vanicms/sdk"
)

// Order is a placed order with its lines.
type Order struct {
	ID                                               int64
	Code, Token, Name, Phone, Address, Note, Payment string
	Status, Currency, Created, Coupon, Staff         string
	PaidAt, PayRef                                   string // card or PayPal: when the provider confirmed it, and its reference
	Total, Discount, Shipping                        int64
	Lines                                            []Line
}

// Statuses in their normal order; "cancelled" is allowed from any status except done.
var Statuses = []string{"new", "confirmed", "shipping", "done", "cancelled"}

var errStock = errors.New("not enough stock")

func randomCode(n int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O/1/I
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

func (s *Shop) checkoutPage(w http.ResponseWriter, r *http.Request) {
	s.checkoutRender(w, r, http.StatusOK, nil, nil)
}

func (s *Shop) checkoutRender(w http.ResponseWriter, r *http.Request, status int, form url.Values, errs []string) {
	ctx := r.Context()
	var lines []Line
	if cart := cartID(w, r, false); cart != "" {
		lines, _ = s.Lines(ctx, s.DB, cart)
	}
	if len(lines) == 0 {
		http.Redirect(w, r, "/shop/cart", http.StatusSeeOther)
		return
	}
	st := s.StoreSettings(ctx)
	if form == nil {
		form = url.Values{}
	}
	pr, _ := priceOrder(total(lines), nil, st, today())
	if code := form.Get("coupon"); code != "" { // the totals show the coupon as the shopper types it
		c, err := findCoupon(ctx, s.DB, code)
		if err == nil {
			pr, err = priceOrder(total(lines), c, st, today())
		}
		if key := couponError(err); key != "" {
			errs = append(errs, key)
		}
	}
	page(w, r, status, "checkout", map[string]any{"Lines": lines, "Total": pr.Total, "Pricing": pr,
		"Cur": s.CurrencyFor(r), "S": st, "F": form, "Errors": errs}, sdk.Page{Title: "shop.checkout.title", NoIndex: true, Section: s.shopSection(r.Context())})
}

func (s *Shop) checkout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_ = r.ParseForm()
	f := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
	if f("website") != "" { // honeypot: humans never see this field
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}
	st := s.StoreSettings(ctx)
	pay := f("payment")
	var errs []string
	if f("name") == "" || len(f("name")) > 120 {
		errs = append(errs, "shop.err.name")
	}
	if digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, f("phone")); len(digits) < 8 || len(digits) > 15 {
		errs = append(errs, "shop.err.phone")
	}
	if f("address") == "" || len(f("address")) > 400 {
		errs = append(errs, "shop.err.address")
	}
	if !(pay == "cod" && st.COD || pay == "bank" && st.Bank || pay == "message" && st.Message || st.payReady(pay, st.Currency)) {
		errs = append(errs, "shop.err.payment")
	}
	if len(errs) > 0 {
		s.checkoutRender(w, r, http.StatusUnprocessableEntity, r.PostForm, errs)
		return
	}
	cart := cartID(w, r, false)
	o, err := s.placeOrder(ctx, cart, Order{Name: f("name"), Phone: f("phone"), Address: f("address"), Note: f("note"), Payment: pay, Currency: st.Currency, Coupon: f("coupon")})
	switch {
	case errors.Is(err, errStock):
		s.checkoutRender(w, r, http.StatusConflict, r.PostForm, []string{"shop.err.stock"})
		return
	case couponError(err) != "":
		s.checkoutRender(w, r, http.StatusUnprocessableEntity, r.PostForm, []string{couponError(err)})
		return
	case err != nil:
		http.Error(w, "Could not place the order", http.StatusInternalServerError)
		return
	}
	if o.Payment == "card" || o.Payment == "paypal" {
		s.requestPayment(o)
	}
	http.Redirect(w, r, "/shop/order/"+o.Code+"?t="+o.Token, http.StatusSeeOther)
}

// placeOrder turns the cart into an order in one transaction: checks and decrements stock, copies prices, empties the cart.
func (s *Shop) placeOrder(ctx context.Context, cart string, o Order) (Order, error) {
	// The settings are read before the transaction opens: a read on the pool while it is open can wait for it forever.
	st := s.StoreSettings(ctx)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	lines, err := s.Lines(ctx, tx, cart)
	if err != nil || len(lines) == 0 {
		return o, errors.New("cart is empty")
	}
	var alerts []lowStockAlert
	o, err = placeLines(ctx, tx, lines, o, st, &alerts)
	if err != nil {
		return o, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE cart = ?`, cart); err != nil {
		return o, err
	}
	if err := tx.Commit(); err != nil {
		return o, err
	}
	s.announce(o)
	s.announceLow(alerts)
	return o, nil
}

// placeLines writes an order for lines inside tx, which the caller commits. It checks and takes stock, prices the order,
// stores it with its lines and writes the audit row, so the online checkout and the API share exactly this path.
// Stock alerts for the level are appended to alerts; the caller announces them after the commit.
func placeLines(ctx context.Context, tx *sql.Tx, lines []Line, o Order, st Store, alerts *[]lowStockAlert) (Order, error) {
	level := int64(st.LowStock)
	for _, l := range lines {
		if l.Stock.Valid && l.Stock.Int64 < l.Qty {
			return o, fmt.Errorf("%w for %s (only %d left)", errStock, l.Name, l.Stock.Int64)
		}
		if err := takeStock(ctx, tx, l.VariantID, l.Qty); err != nil {
			return o, err
		}
		left, tracked, err := stockOf(ctx, tx, l.VariantID)
		if err != nil {
			return o, err
		}
		if tracked && left <= level && left+l.Qty > level { // this order is the one that crossed the level
			*alerts = append(*alerts, lowStockAlert{ProductID: l.ProductID, VariantID: l.VariantID, Name: l.Name, Stock: left, Level: level})
		}
	}
	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	coupon, err := findCoupon(ctx, tx, o.Coupon)
	if err != nil {
		return o, err
	}
	pr, err := priceOrder(total(lines), coupon, st, today())
	if err != nil {
		return o, err
	}
	if coupon != nil {
		// The count is checked and taken in one statement, so two orders cannot both take the last use.
		res, err := tx.ExecContext(ctx, `UPDATE shop_coupons SET uses = uses + 1 WHERE id = ? AND (max_uses = 0 OR uses < max_uses)`, coupon.ID)
		if err != nil {
			return o, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return o, ErrCouponUsedUp
		}
	}
	o.Code, o.Token, o.Total = randomCode(8), hex.EncodeToString(tok), pr.Total
	o.Discount, o.Shipping, o.Coupon = pr.Discount, pr.Shipping, pr.Coupon
	res, err := tx.ExecContext(ctx, `INSERT INTO shop_orders (code, view_token, customer_name, phone, address, note, payment, currency, total, discount, shipping, coupon)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, o.Code, o.Token, o.Name, o.Phone, o.Address, o.Note, o.Payment, o.Currency, o.Total, o.Discount, o.Shipping, o.Coupon)
	if err != nil {
		return o, err
	}
	o.ID, _ = res.LastInsertId()
	for _, l := range lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_order_items (order_id, product_id, variant_id, name, price, qty) VALUES (?, ?, ?, ?, ?, ?)`,
			o.ID, l.ProductID, l.VariantID, l.Name, l.Price, l.Qty); err != nil {
			return o, err
		}
	}
	for _, l := range lines {
		o.Lines = append(o.Lines, Line{VariantID: l.VariantID, Name: l.Name, Price: l.Price, Qty: l.Qty})
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULL, 'order.created', 'shop_order', ?, ?)`,
		o.ID, o.Code); err != nil {
		return o, err
	}
	return o, nil
}

func (s *Shop) loadOrder(ctx context.Context, where string, arg any) (Order, error) {
	var o Order
	err := s.DB.QueryRowContext(ctx, `SELECT id, code, view_token, customer_name, phone, address, note, payment, status, currency, total, discount, shipping, coupon, created_at, staff_note, paid_at, pay_ref
		FROM shop_orders WHERE `+where, arg).Scan(&o.ID, &o.Code, &o.Token, &o.Name, &o.Phone, &o.Address, &o.Note, &o.Payment, &o.Status, &o.Currency, &o.Total, &o.Discount, &o.Shipping, &o.Coupon, &o.Created, &o.Staff, &o.PaidAt, &o.PayRef)
	if err != nil {
		return o, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(variant_id, 0), name, price, qty FROM shop_order_items WHERE order_id = ?`, o.ID)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.VariantID, &l.Name, &l.Price, &l.Qty); err != nil {
			return o, err
		}
		o.Lines = append(o.Lines, l)
	}
	return o, rows.Err()
}

// customerOrder loads an order only when the secret token from the link matches.
func (s *Shop) customerOrder(r *http.Request) (Order, bool) {
	o, err := s.loadOrder(r.Context(), `code = ?`, r.PathValue("code"))
	if err != nil || subtle.ConstantTimeCompare([]byte(o.Token), []byte(r.URL.Query().Get("t"))) != 1 {
		return o, false
	}
	return o, true
}

func (s *Shop) orderPage(w http.ResponseWriter, r *http.Request) {
	o, ok := s.customerOrder(r)
	if !ok {
		sdk.WritePage(w, sdk.Page{Status: http.StatusNotFound, Title: "Not found", NoIndex: true, Body: "<h1>" + T(sdk.Locale(r), "shop.order.notfound") + "</h1>"})
		return
	}
	st := s.StoreSettings(r.Context())
	cur := CurrencyOf(o.Currency).In(sdk.FormatOf(r))
	page(w, r, http.StatusOK, "order", map[string]any{"O": o, "Cur": cur, "S": st,
		"BankName": bankName(st.BankBIN), "MsgLink": messageLink(st, o, cur),
		"PayReady": st.payReady(o.Payment, o.Currency), "PayFailed": r.URL.Query().Get("pay") == "failed"}, sdk.Page{Title: "Order " + o.Code, NoIndex: true, Section: s.shopSection(r.Context())})
}

func (s *Shop) orderQR(w http.ResponseWriter, r *http.Request) {
	o, ok := s.customerOrder(r)
	st := s.StoreSettings(r.Context())
	if !ok || o.Payment != "bank" || st.BankBIN == "" || o.Currency != "VND" {
		http.NotFound(w, r)
		return
	}
	png, err := qrcode.Encode(VietQR(st.BankBIN, st.BankAccount, o.Total, o.Code), qrcode.Medium, 320)
	if err != nil {
		http.Error(w, "QR error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(png)
}

func bankName(bin string) string {
	for _, b := range Banks {
		if b[0] == bin {
			return b[1]
		}
	}
	return bin
}

// messageLink opens the owner's chat app with the order prefilled (Zalo has no text parameter).
func messageLink(st Store, o Order, cur Currency) string {
	text := url.QueryEscape(fmt.Sprintf("Order %s — %s — %s", o.Code, o.Name, cur.Format(o.Total)))
	id := strings.TrimSpace(st.MsgID)
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, id)
	switch st.MsgApp {
	case "zalo":
		return "https://zalo.me/" + digits
	case "whatsapp":
		return "https://wa.me/" + digits + "?text=" + text
	case "messenger":
		return "https://m.me/" + url.PathEscape(id)
	case "telegram":
		return "https://t.me/" + url.PathEscape(strings.TrimPrefix(id, "@"))
	}
	return ""
}

// ---- admin ----

func (s *Shop) adminOrders(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	q, args := `SELECT id, code, customer_name, phone, payment, status, currency, total, created_at FROM shop_orders`, []any{}
	if status != "" {
		q, args = q+` WHERE status = ?`, append(args, status)
	}
	rows, err := s.DB.QueryContext(r.Context(), q+` ORDER BY id DESC LIMIT 300`, args...)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var list []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.Code, &o.Name, &o.Phone, &o.Payment, &o.Status, &o.Currency, &o.Total, &o.Created); err == nil {
			list = append(list, o)
		}
	}
	var newCount int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM shop_orders WHERE status = 'new'`).Scan(&newCount)
	render(w, r, http.StatusOK, "admin_orders", map[string]any{"Title": "shop.admin.orders", "Orders": list, "Status": status,
		"Statuses": Statuses, "New": newCount, "Cur": s.CurrencyFor(r)})
}

func (s *Shop) adminOrder(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	o, err := s.loadOrder(r.Context(), `id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	render(w, r, http.StatusOK, "admin_order", map[string]any{"Title": "shop.admin.order", "O": o, "Cur": CurrencyOf(o.Currency).In(sdk.FormatOf(r)), "Statuses": Statuses})
}

func (s *Shop) adminOrderStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	next := r.FormValue("status")
	o, err := s.loadOrder(ctx, `id = ?`, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	valid := false
	for _, st := range Statuses {
		valid = valid || st == next
	}
	if !valid || o.Status == "cancelled" || o.Status == "done" && next == "cancelled" {
		http.Error(w, "This status change is not allowed", http.StatusUnprocessableEntity)
		return
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if next == "cancelled" { // put tracked stock back
		for _, l := range o.Lines {
			if err := giveStock(ctx, tx, l.VariantID, l.Qty); err != nil {
				http.Error(w, "Could not update", http.StatusInternalServerError)
				return
			}
		}
	}
	uid, _ := strconv.ParseInt(r.Header.Get("X-Vani-User"), 10, 64)
	_, err1 := tx.ExecContext(ctx, `UPDATE shop_orders SET status = ?, updated_at = datetime('now') WHERE id = ?`, next, id)
	_, err2 := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (?, 'order.status', 'shop_order', ?, ?)`,
		uid, id, o.Status+" → "+next)
	if err1 != nil || err2 != nil || tx.Commit() != nil {
		http.Error(w, "Could not update", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/orders/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}
