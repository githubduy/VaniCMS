package catalog

import (
	"context"
	"errors"
	"testing"
)

func TestPriceOrder(t *testing.T) {
	flat := Store{ShippingFee: 30000, FreeShipFrom: 500000}
	tests := []struct {
		name     string
		subtotal int64
		coupon   *Coupon
		st       Store
		want     Pricing
		err      error
	}{
		{"no coupon, below threshold pays shipping", 200000, nil, flat, Pricing{Subtotal: 200000, Shipping: 30000, Total: 230000}, nil},
		{"free shipping at the threshold", 500000, nil, flat, Pricing{Subtotal: 500000, Total: 500000}, nil},
		{"no shipping fee configured", 200000, nil, Store{}, Pricing{Subtotal: 200000, Total: 200000}, nil},
		{"percent coupon", 200000, &Coupon{Code: "TEN", Percent: true, Amount: 10, Active: true}, flat,
			Pricing{Subtotal: 200000, Discount: 20000, Shipping: 30000, Total: 210000, Coupon: "TEN"}, nil},
		{"fixed coupon never exceeds the products", 20000, &Coupon{Code: "BIG", Amount: 50000, Active: true}, Store{},
			Pricing{Subtotal: 20000, Discount: 20000, Total: 0, Coupon: "BIG"}, nil},
		{"discount lifts the order to free shipping", 530000, &Coupon{Code: "OFF", Amount: 30000, Active: true}, flat,
			Pricing{Subtotal: 530000, Discount: 30000, Total: 500000, Coupon: "OFF"}, nil},
		{"discount leaves it below the threshold", 520000, &Coupon{Code: "LOW", Amount: 30000, Active: true}, flat,
			Pricing{Subtotal: 520000, Discount: 30000, Shipping: 30000, Total: 520000, Coupon: "LOW"}, nil},
		{"minimum not reached", 100000, &Coupon{Code: "MIN", Amount: 10000, MinSubtotal: 200000, Active: true}, flat, Pricing{}, ErrCouponMinimum},
		{"expired yesterday", 200000, &Coupon{Code: "OLD", Amount: 10000, ExpiresAt: "2026-10-31", Active: true}, flat, Pricing{}, ErrCouponExpired},
		{"expires today still works", 200000, &Coupon{Code: "TODAY", Amount: 10000, ExpiresAt: "2026-11-02", Active: true}, flat,
			Pricing{Subtotal: 200000, Discount: 10000, Total: 220000, Shipping: 30000, Coupon: "TODAY"}, nil},
		{"used up", 200000, &Coupon{Code: "GONE", Amount: 10000, MaxUses: 5, Uses: 5, Active: true}, flat, Pricing{}, ErrCouponUsedUp},
		{"paused", 200000, &Coupon{Code: "PAUSE", Amount: 10000, Active: false}, flat, Pricing{}, ErrCouponInactive},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := priceOrder(tc.subtotal, tc.coupon, tc.st, "2026-11-02")
			if !errors.Is(err, tc.err) {
				t.Fatalf("error %v, want %v", err, tc.err)
			}
			if tc.err == nil && got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCouponLookupIgnoresCase(t *testing.T) {
	s := newSampleShop(t)
	ctx := context.Background()
	if _, err := s.DB.Exec(`INSERT INTO shop_coupons (code, percent, amount) VALUES ('SPRING', 1, 15)`); err != nil {
		t.Fatal(err)
	}
	c, err := findCoupon(ctx, s.DB, "spring")
	if err != nil {
		t.Fatal(err)
	}
	if c.Code != "SPRING" || !c.Percent || c.Amount != 15 {
		t.Fatalf("got %+v", c)
	}
	if _, err := findCoupon(ctx, s.DB, "nope"); !errors.Is(err, ErrCouponUnknown) {
		t.Fatalf("unknown code: %v", err)
	}
	if c, err := findCoupon(ctx, s.DB, ""); c != nil || err != nil {
		t.Fatalf("empty code should mean no coupon, got %v %v", c, err)
	}
}
