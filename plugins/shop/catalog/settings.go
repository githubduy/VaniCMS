package catalog

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

// Store is the shop configuration (journey step 03:30). Stored in core `settings` with owner "shop".
type Store struct {
	Name, Country, Currency string
	COD, Bank, Message      bool
	BankBIN, BankAccount    string      // VietQR (Vietnam)
	BankHolder, BankDetails string      // holder name; free text (IBAN/SWIFT) outside Vietnam
	MsgApp, MsgID           string      // zalo | whatsapp | messenger | telegram + phone/page/user
	LowStock                int         // a variant with this many left or fewer is reported as running low
	ShippingFee             int64       // flat shipping fee in minor units; 0 = free
	FreeShipFrom            int64       // products from this amount ship free; 0 = never waived
	Card, PayPal            bool        // offer cards (Visa, Mastercard) and PayPal; the Payments module must be able to take them
	Ready                   []payMethod // what the Payments module can take now (see payments.go)
}

var storeKeys = []string{"name", "country", "currency", "cod", "bank", "message", "bank_bin", "bank_account", "bank_holder", "bank_details", "msg_app", "msg_id", "low_stock", "shipping_fee", "free_ship_from",
	"card", "paypal"}

// Banks offered for VietQR (BIN → name). Owners elsewhere type bank details as text.
var Banks = [][2]string{
	{"970436", "Vietcombank"}, {"970415", "VietinBank"}, {"970418", "BIDV"}, {"970405", "Agribank"},
	{"970407", "Techcombank"}, {"970422", "MB Bank"}, {"970416", "ACB"}, {"970432", "VPBank"},
	{"970423", "TPBank"}, {"970403", "Sacombank"},
}

// StoreSettings loads the configuration with country-based defaults.
func (s *Shop) StoreSettings(ctx context.Context) Store {
	v := map[string]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM settings WHERE owner = 'shop'`)
	if err == nil {
		for rows.Next() {
			var k, val string
			if rows.Scan(&k, &val) == nil {
				v[k] = val
			}
		}
		rows.Close()
	}
	st := Store{
		Name: v["name"], Country: v["country"], Currency: v["currency"],
		COD: v["cod"] != "0", Bank: v["bank"] == "1", Message: v["message"] == "1",
		BankBIN: v["bank_bin"], BankAccount: v["bank_account"], BankHolder: v["bank_holder"], BankDetails: v["bank_details"],
		MsgApp: v["msg_app"], MsgID: v["msg_id"], LowStock: lowLevel(v["low_stock"]),
		ShippingFee: amountSetting(v["shipping_fee"]), FreeShipFrom: amountSetting(v["free_ship_from"]),
		Card: v["card"] == "1", PayPal: v["paypal"] == "1",
		Ready: s.readyMethods(ctx),
	}
	if st.Name == "" {
		_ = s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE owner='core' AND key='site_name'`).Scan(&st.Name)
	}
	if st.Country == "" {
		st.Country = "VN"
	}
	if st.Currency == "" {
		st.Currency = DefaultCurrency(st.Country)
	}
	if st.MsgApp == "" {
		st.MsgApp = map[bool]string{true: "zalo", false: "whatsapp"}[st.Country == "VN"]
	}
	return st
}

// DefaultCurrency picks the currency for a country code.
func DefaultCurrency(country string) string {
	switch country {
	case "VN":
		return "VND"
	case "US":
		return "USD"
	case "JP":
		return "JPY"
	case "GB":
		return "GBP"
	case "DE", "FR", "IT", "ES", "NL":
		return "EUR"
	}
	return "USD"
}

func (s *Shop) saveStore(ctx context.Context, st Store) error {
	b := func(x bool) string {
		if x {
			return "1"
		}
		return "0"
	}
	vals := []string{st.Name, st.Country, st.Currency, b(st.COD), b(st.Bank), b(st.Message), st.BankBIN, st.BankAccount, st.BankHolder, st.BankDetails, st.MsgApp, st.MsgID, strconv.Itoa(st.LowStock),
		strconv.FormatInt(st.ShippingFee, 10), strconv.FormatInt(st.FreeShipFrom, 10),
		b(st.Card), b(st.PayPal)}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, k := range storeKeys {
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (owner, key, value) VALUES ('shop', ?, ?)
			ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`, k, vals[i]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Shop) adminStore(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Title": "shop.admin.store", "S": s.StoreSettings(r.Context()), "Banks": Banks, "Currencies": Currencies,
		"Saved": r.URL.Query().Get("saved") == "1"}
	if r.Method == http.MethodPost {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		st := Store{Name: f("name"), Country: strings.ToUpper(f("country")), Currency: strings.ToUpper(f("currency")),
			COD: f("cod") == "1", Bank: f("bank") == "1", Message: f("message") == "1",
			BankBIN: f("bank_bin"), BankAccount: f("bank_account"), BankHolder: strings.ToUpper(f("bank_holder")), BankDetails: f("bank_details"),
			MsgApp: f("msg_app"), MsgID: f("msg_id")}
		var errs []string
		cur := CurrencyOf(st.Currency)
		prev := s.StoreSettings(r.Context())
		if _, ok := r.Form["shipping_fee"]; !ok {
			st.ShippingFee = prev.ShippingFee // a form without the field keeps the fee
		} else if v, ok := cur.ParseAmount(f("shipping_fee")); ok || f("shipping_fee") == "" {
			st.ShippingFee = v
		} else {
			errs = append(errs, "shop.admin.err.shipping")
		}
		if _, ok := r.Form["free_ship_from"]; !ok {
			st.FreeShipFrom = prev.FreeShipFrom
		} else if v, ok := cur.ParseAmount(f("free_ship_from")); ok || f("free_ship_from") == "" {
			st.FreeShipFrom = v
		} else {
			errs = append(errs, "shop.admin.err.shipping")
		}
		if _, ok := r.Form["low_stock"]; !ok {
			st.LowStock = s.StoreSettings(r.Context()).LowStock // a form without the field keeps the level
		} else if n, err := strconv.Atoi(f("low_stock")); err == nil && n >= 0 && n <= 10000 {
			st.LowStock = n
		} else {
			errs = append(errs, "shop.admin.err.lowstock")
		}
		st.Card, st.PayPal, st.Ready = f("card") == "1", f("paypal") == "1", prev.Ready
		if st.Card && !st.gatewayReady("card", st.Currency) || st.PayPal && !st.gatewayReady("paypal", st.Currency) {
			errs = append(errs, "shop.admin.err.gateway")
		}
		if !st.COD && !st.Bank && !st.Message && !st.Card && !st.PayPal {
			errs = append(errs, "shop.admin.err.orders")
		}
		if st.Bank && st.Country == "VN" && (st.BankBIN == "" || st.BankAccount == "") {
			errs = append(errs, "shop.admin.err.bank")
		}
		if st.Message && st.MsgID == "" {
			errs = append(errs, "shop.admin.err.msgid")
		}
		if len(errs) == 0 {
			if err := s.saveStore(r.Context(), st); err != nil {
				http.Error(w, "Could not save", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/admin/shop/settings?saved=1", http.StatusSeeOther)
			return
		}
		data["S"], data["Errors"] = st, errs
		render(w, r, http.StatusUnprocessableEntity, "admin_store", data)
		return
	}
	render(w, r, http.StatusOK, "admin_store", data)
}

// amountSetting reads a stored amount in minor units; anything unreadable counts as 0.
func amountSetting(v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
