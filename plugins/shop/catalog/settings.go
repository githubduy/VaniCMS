package catalog

import (
	"context"
	"net/http"
	"strings"
)

// Store is the shop configuration (journey step 03:30). Stored in core `settings` with owner "shop".
type Store struct {
	Name, Country, Currency string
	COD, Bank, Message      bool
	BankBIN, BankAccount    string // VietQR (Vietnam)
	BankHolder, BankDetails string // holder name; free text (IBAN/SWIFT) outside Vietnam
	MsgApp, MsgID           string // zalo | whatsapp | messenger | telegram + phone/page/user
}

var storeKeys = []string{"name", "country", "currency", "cod", "bank", "message", "bank_bin", "bank_account", "bank_holder", "bank_details", "msg_app", "msg_id"}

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
		MsgApp: v["msg_app"], MsgID: v["msg_id"],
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
	vals := []string{st.Name, st.Country, st.Currency, b(st.COD), b(st.Bank), b(st.Message), st.BankBIN, st.BankAccount, st.BankHolder, st.BankDetails, st.MsgApp, st.MsgID}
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
	data := map[string]any{"Title": "Store settings", "S": s.StoreSettings(r.Context()), "Banks": Banks, "Currencies": Currencies,
		"Saved": r.URL.Query().Get("saved") == "1"}
	if r.Method == http.MethodPost {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		st := Store{Name: f("name"), Country: strings.ToUpper(f("country")), Currency: strings.ToUpper(f("currency")),
			COD: f("cod") == "1", Bank: f("bank") == "1", Message: f("message") == "1",
			BankBIN: f("bank_bin"), BankAccount: f("bank_account"), BankHolder: strings.ToUpper(f("bank_holder")), BankDetails: f("bank_details"),
			MsgApp: f("msg_app"), MsgID: f("msg_id")}
		var errs []string
		if !st.COD && !st.Bank && !st.Message {
			errs = append(errs, "Turn on at least one way to receive orders.")
		}
		if st.Bank && st.Country == "VN" && (st.BankBIN == "" || st.BankAccount == "") {
			errs = append(errs, "Choose your bank and enter the account number.")
		}
		if st.Message && st.MsgID == "" {
			errs = append(errs, "Enter the phone number or page that receives messages.")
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
		render(w, http.StatusUnprocessableEntity, "admin_store", data)
		return
	}
	render(w, http.StatusOK, "admin_store", data)
}
