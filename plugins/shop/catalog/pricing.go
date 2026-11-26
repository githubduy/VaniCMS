package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Coupons and shipping fees. A coupon takes a percentage or a fixed amount off the products; the shipping fee is added
// unless the discounted products reach the store's free-shipping threshold. An order keeps the discount, the fee and
// the coupon code it was charged with (shop_orders.discount, shipping, coupon).

// Coupon is one row of shop_coupons.
type Coupon struct {
	ID          int64
	Code        string
	Percent     bool  // true: Amount is a percentage (1–100); false: Amount is in minor units of the store currency
	Amount      int64 // see Percent
	MinSubtotal int64 // the products must add up to at least this much before the coupon applies
	ExpiresAt   string
	MaxUses     int64 // 0 = no limit
	Uses        int64
	Active      bool
}

// Reasons a coupon does not apply. The checkout shows the matching message.
var (
	ErrCouponUnknown  = errors.New("coupon not found")
	ErrCouponInactive = errors.New("coupon is not active")
	ErrCouponExpired  = errors.New("coupon has expired")
	ErrCouponUsedUp   = errors.New("coupon has been used up")
	ErrCouponMinimum  = errors.New("order is below the coupon minimum")
)

// Pricing is what an order costs: the products, the discount, the shipping fee and the total charged.
type Pricing struct {
	Subtotal, Discount, Shipping, Total int64
	Coupon                              string
}

// check reports why the coupon does not apply to products worth subtotal on day today (YYYY-MM-DD), or nil.
func (c *Coupon) check(subtotal int64, today string) error {
	switch {
	case !c.Active:
		return ErrCouponInactive
	case c.ExpiresAt != "" && today > c.ExpiresAt:
		return ErrCouponExpired
	case c.MaxUses > 0 && c.Uses >= c.MaxUses:
		return ErrCouponUsedUp
	case subtotal < c.MinSubtotal:
		return ErrCouponMinimum
	}
	return nil
}

// priceOrder works out what an order costs. The discount never exceeds the products. The shipping fee is waived when
// the discounted products reach the free-shipping threshold (0 = no threshold) and there is something to ship.
func priceOrder(subtotal int64, c *Coupon, st Store, today string) (Pricing, error) {
	p := Pricing{Subtotal: subtotal}
	if c != nil {
		if err := c.check(subtotal, today); err != nil {
			return p, err
		}
		if c.Percent {
			p.Discount = subtotal * c.Amount / 100
		} else {
			p.Discount = c.Amount
		}
		if p.Discount > subtotal {
			p.Discount = subtotal
		}
		p.Coupon = c.Code
	}
	after := subtotal - p.Discount
	if after > 0 && !(st.FreeShipFrom > 0 && after >= st.FreeShipFrom) {
		p.Shipping = st.ShippingFee
	}
	p.Total = after + p.Shipping
	return p, nil
}

// querier is what the coupon lookup needs: the pool or an open transaction.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// findCoupon loads a coupon by its code (case does not matter). An empty code means no coupon.
func findCoupon(ctx context.Context, q querier, code string) (*Coupon, error) {
	if code == "" {
		return nil, nil
	}
	var c Coupon
	err := q.QueryRowContext(ctx, `SELECT id, code, percent, amount, min_subtotal, expires_at, max_uses, uses, active
		FROM shop_coupons WHERE code = ?`, code).Scan(&c.ID, &c.Code, &c.Percent, &c.Amount, &c.MinSubtotal, &c.ExpiresAt, &c.MaxUses, &c.Uses, &c.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCouponUnknown
	}
	return &c, err
}

// today is the store's day for expiry checks.
func today() string { return time.Now().UTC().Format("2006-01-02") }

// couponError maps a coupon error to its translation key, or "" for other errors.
func couponError(err error) string {
	switch {
	case errors.Is(err, ErrCouponUnknown):
		return "shop.coupon.err.unknown"
	case errors.Is(err, ErrCouponInactive):
		return "shop.coupon.err.inactive"
	case errors.Is(err, ErrCouponExpired):
		return "shop.coupon.err.expired"
	case errors.Is(err, ErrCouponUsedUp):
		return "shop.coupon.err.usedup"
	case errors.Is(err, ErrCouponMinimum):
		return "shop.coupon.err.minimum"
	}
	return ""
}
