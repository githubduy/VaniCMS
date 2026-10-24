package catalog

import (
	"context"

	"github.com/vanicms/vanicms/sdk"
)

// Checks are the shop's readiness items for publishing the store.
func (s *Shop) Checks(ctx context.Context) []sdk.Check {
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_products WHERE status = 'published'`).Scan(&n)
	st := s.StoreSettings(ctx)
	bankOK := !st.Bank || (st.Country == "VN" && st.BankBIN != "" && st.BankAccount != "") ||
		(st.Country != "VN" && st.BankDetails != "")
	return []sdk.Check{
		{Label: "shop.check.products", OK: n > 0, URL: "/admin/shop/products"},
		{Label: "shop.check.orders", OK: st.COD || st.Bank || st.Message, URL: "/admin/shop/settings"},
		{Label: "shop.check.bank", OK: bankOK, URL: "/admin/shop/settings"},
	}
}
