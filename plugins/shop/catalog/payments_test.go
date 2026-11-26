package catalog

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// Card and PayPal are offered only when the shop switch is on and the Payments module published the method for the
// currency. The store never checks keys itself.
func TestGatewayReadiness(t *testing.T) {
	ready := []payMethod{{Method: "card"}, {Method: "paypal", Currencies: []string{"USD", "EUR"}}}
	st := Store{Currency: "USD", Card: true, PayPal: true, Ready: ready}
	if !st.CardReady() || !st.PayPalReady() {
		t.Fatal("both switched on and published: both should be offered")
	}
	if (Store{Currency: "USD", Card: true}).CardReady() {
		t.Fatal("card switched on without the Payments module is not offered")
	}
	if (Store{Currency: "USD", Ready: ready}).CardReady() {
		t.Fatal("the module publishes card, but the shop does not offer it")
	}
	if (Store{Currency: "VND", PayPal: true, Ready: ready}).PayPalReady() {
		t.Fatal("PayPal must not be offered in a currency the module does not take")
	}
	if !(Store{Currency: "VND", Card: true, Ready: ready}).CardReady() {
		t.Fatal("card takes any currency")
	}
}

// The payment migrations rebuild shop_orders; existing orders and their lines must survive them.
func TestPaymentMigrationKeepsOrders(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"001_catalog.sql", "002_orders.sql", "003_variant_overrides.sql", "004_coupons_shipping.sql", "005_staff_notes_featured.sql"} {
		if _, err := db.Exec(Migrations[name]); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := db.Exec(`INSERT INTO shop_orders (code, view_token, customer_name, phone, address, payment, currency, total)
		VALUES ('OLD1', 'tok', 'Minh', '0905', 'Hue', 'cod', 'VND', 199000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shop_order_items (order_id, name, price, qty) SELECT id, 'T-shirt', 199000, 1 FROM shop_orders WHERE code = 'OLD1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(Migrations["006_card_paypal.sql"]); err != nil {
		t.Fatalf("006: %v", err)
	}
	var orders, items int
	_ = db.QueryRow(`SELECT COUNT(*) FROM shop_orders WHERE code = 'OLD1' AND payment = 'cod'`).Scan(&orders)
	_ = db.QueryRow(`SELECT COUNT(*) FROM shop_order_items WHERE name = 'T-shirt'`).Scan(&items)
	if orders != 1 || items != 1 {
		t.Fatalf("after 006: orders = %d, items = %d; want 1 and 1", orders, items)
	}
	if _, err := db.Exec(`UPDATE shop_orders SET payment = 'card' WHERE code = 'OLD1'`); err != nil {
		t.Fatalf("card payment value refused: %v", err)
	}
}
