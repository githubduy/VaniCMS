package catalog

import (
	"context"
	"fmt"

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
		{Label: "At least one product is published", OK: n > 0, Detail: fmt.Sprintf("%d published", n), URL: "/admin/shop/products"},
		{Label: "At least one way to receive orders is on", OK: st.COD || st.Bank || st.Message, URL: "/admin/shop/settings"},
		{Label: "Bank details are complete", OK: bankOK, URL: "/admin/shop/settings"},
	}
}
