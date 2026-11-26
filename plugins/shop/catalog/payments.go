package catalog

import (
	"context"
	"encoding/json"
	"log"
	"slices"

	"github.com/vanicms/vanicms/sdk"
)

// Card and PayPal are taken by the Payments module (plugins/payments), which keeps the provider keys. The shop asks it
// for a payment when the order is placed, sends the shopper to the module's start link, and marks the order paid when
// the module reports the payment as confirmed. The shop decides which methods it offers; the module decides which
// ones it can take right now.

// payMethod is a way to pay that the Payments module can take now, as it publishes it in the settings table.
type payMethod struct {
	Method     string   `json:"method"`
	Currencies []string `json:"currencies"` // empty means any currency
}

// readyMethods reads the methods the Payments module published. Without the module there are none.
func (s *Shop) readyMethods(ctx context.Context) []payMethod {
	var raw string
	if err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE owner = 'payments' AND key = 'methods'`).Scan(&raw); err != nil {
		return nil
	}
	var out []payMethod
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

// gatewayReady reports whether the Payments module can take the method in the currency now.
func (st Store) gatewayReady(method, currency string) bool {
	for _, m := range st.Ready {
		if m.Method == method && (len(m.Currencies) == 0 || slices.Contains(m.Currencies, currency)) {
			return true
		}
	}
	return false
}

// payReady reports whether a shopper may pay with the method: the owner offers it and the module can take it.
func (st Store) payReady(method, currency string) bool {
	switch method {
	case "card":
		return st.Card && st.gatewayReady("card", currency)
	case "paypal":
		return st.PayPal && st.gatewayReady("paypal", currency)
	}
	return false
}

// CardReady reports whether cards are offered at checkout.
func (st Store) CardReady() bool { return st.payReady("card", st.Currency) }

// PayPalReady reports whether PayPal is offered at checkout.
func (st Store) PayPalReady() bool { return st.payReady("paypal", st.Currency) }

func orderURL(o Order) string { return "/shop/order/" + o.Code + "?t=" + o.Token }

// requestPayment asks the Payments module to take the payment of a card or PayPal order. The order code is the key, so
// a retry after a lost answer does not ask twice.
func (s *Shop) requestPayment(o Order) {
	err := sdk.EmitOnce("payment:"+o.Code, "payment.requested", map[string]any{"owner": "shop", "ref": o.Code,
		"token": o.Token, "method": o.Payment, "amount": o.Total, "decimals": CurrencyOf(o.Currency).Decimals,
		"currency": o.Currency, "description": "Order " + o.Code, "return_path": orderURL(o)})
	if err != nil {
		log.Printf("shop: payment for order %s not requested: %v", o.Code, err)
	}
}

// paymentPaid runs when the Payments module reports a confirmed payment. Only the shop's own orders are marked.
func (s *Shop) paymentPaid(payload json.RawMessage) (any, error) {
	var in struct {
		Owner       string `json:"owner"`
		Ref         string `json:"ref"`
		ProviderRef string `json:"provider_ref"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	if in.Owner != "shop" {
		return nil, nil
	}
	return nil, s.markPaid(context.Background(), in.Ref, in.ProviderRef)
}

// markPaid records a confirmed payment once; a repeated confirmation changes nothing.
func (s *Shop) markPaid(ctx context.Context, code, ref string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE shop_orders SET paid_at = datetime('now'), pay_ref = ? WHERE code = ? AND paid_at = ''`, ref, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail)
			SELECT NULL, 'order.paid', 'shop_order', id, code FROM shop_orders WHERE code = ?`, code); err != nil {
			return err
		}
	}
	return tx.Commit()
}
