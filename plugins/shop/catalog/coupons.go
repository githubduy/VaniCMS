package catalog

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The coupon pages of the shop admin: a list with a form to add a coupon, a switch to pause one, and delete.

// couponRow is a coupon as the list shows it.
type couponRow struct {
	Coupon
	Expires string
}

func (s *Shop) adminCoupons(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, code, percent, amount, min_subtotal, expires_at, max_uses, uses, active FROM shop_coupons ORDER BY id DESC`)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var list []couponRow
	for rows.Next() {
		var c couponRow
		if err := rows.Scan(&c.ID, &c.Code, &c.Percent, &c.Amount, &c.MinSubtotal, &c.ExpiresAt, &c.MaxUses, &c.Uses, &c.Active); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		list = append(list, c)
	}
	data := map[string]any{"Title": "shop.coupons.title", "List": list, "Cur": s.Currency(r.Context()),
		"Saved": r.URL.Query().Get("saved"), "Errors": []string{}}
	if key := r.URL.Query().Get("err"); key != "" {
		data["Errors"] = []string{"shop.coupons.err." + key}
	}
	render(w, r, http.StatusOK, "admin_coupons", data)
}

// adminCouponSave adds a coupon. The percentage is 1–100; a fixed amount is written in the store currency.
func (s *Shop) adminCouponSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur := s.Currency(ctx)
	f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	code := strings.ToUpper(strings.ReplaceAll(f("code"), " ", ""))
	c := Coupon{Code: code, Percent: f("kind") == "percent", Active: f("active") == "1"}
	fail := func(key string) {
		http.Redirect(w, r, "/admin/shop/coupons?err="+key, http.StatusSeeOther)
	}
	if code == "" || len(code) > 40 {
		fail("code")
		return
	}
	if c.Percent {
		n, err := strconv.ParseInt(f("amount"), 10, 64)
		if err != nil || n < 1 || n > 100 {
			fail("amount")
			return
		}
		c.Amount = n
	} else {
		v, ok := cur.ParseAmount(f("amount"))
		if !ok || v < 1 {
			fail("amount")
			return
		}
		c.Amount = v
	}
	if f("min_subtotal") != "" {
		v, ok := cur.ParseAmount(f("min_subtotal"))
		if !ok {
			fail("min")
			return
		}
		c.MinSubtotal = v
	}
	if e := f("expires_at"); e != "" {
		if _, err := time.Parse("2006-01-02", e); err != nil {
			fail("expires")
			return
		}
		c.ExpiresAt = e
	}
	if f("max_uses") != "" {
		n, err := strconv.ParseInt(f("max_uses"), 10, 64)
		if err != nil || n < 0 {
			fail("maxuses")
			return
		}
		c.MaxUses = n
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO shop_coupons (code, percent, amount, min_subtotal, expires_at, max_uses, active)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.Code, c.Percent, c.Amount, c.MinSubtotal, c.ExpiresAt, c.MaxUses, c.Active)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			fail("taken")
			return
		}
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/coupons?saved=1", http.StatusSeeOther)
}

// adminCouponToggle pauses or resumes a coupon.
func (s *Shop) adminCouponToggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_, err := s.DB.ExecContext(r.Context(), `UPDATE shop_coupons SET active = 1 - active WHERE id = ?`, id)
	if err != nil {
		http.Error(w, "Could not update", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/coupons", http.StatusSeeOther)
}

// adminCouponDelete removes a coupon. Orders keep the code they used.
func (s *Shop) adminCouponDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_, err := s.DB.ExecContext(r.Context(), `DELETE FROM shop_coupons WHERE id = ?`, id)
	if err != nil {
		http.Error(w, "Could not delete", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/coupons", http.StatusSeeOther)
}
