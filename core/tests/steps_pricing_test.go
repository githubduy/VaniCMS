package tests

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// shopHasSimple adds a product without sizes; its price and stock sit on the product.
func (w *world) shopHasSimple(name, price string, stock int) error {
	form := url.Values{"name": {name}, "price": {price}, "stock": {strconv.Itoa(stock)}, "action": {"publish"}}
	if err := w.postProduct(w.client, "", form); err != nil {
		return err
	}
	return w.status(303)
}

type savedOption struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// saveProduct posts the admin product form the way a browser does: every variant row keeps the value it
// shows (its current price and stock), except the sizes listed in sizePrices, which get a new price.
func (w *world) saveProduct(name, price, stock string, sizePrices map[string]string) error {
	var id int64
	var opts string
	if err := w.app.DB.QueryRow(`SELECT id, options FROM shop_products WHERE name = ?`, name).Scan(&id, &opts); err != nil {
		return err
	}
	var options []savedOption
	_ = json.Unmarshal([]byte(opts), &options)
	form := url.Values{"name": {name}, "price": {price}, "stock": {stock}, "action": {"publish"}}
	if len(options) > 0 {
		form.Set("option1_name", options[0].Name)
		form.Set("option1_values", strings.Join(options[0].Values, ", "))
	}
	rows, err := w.app.DB.Query(`SELECT v.id, v.label,
		CASE WHEN v.options = '{}' THEN p.stock ELSE COALESCE(v.stock_override, p.stock) END,
		COALESCE(v.price_override, p.price)
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.product_id = ?`, id)
	if err != nil {
		return err
	}
	type row struct {
		id    int64
		label string
		stock sql.NullInt64
		price int64
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.label, &r.stock, &r.price); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		p := strconv.FormatInt(r.price, 10)
		if v, ok := sizePrices[r.label]; ok {
			p = v
		}
		form.Set(fmt.Sprintf("variant_price_%d", r.id), p)
		s := ""
		if r.stock.Valid {
			s = strconv.FormatInt(r.stock.Int64, 10)
		}
		form.Set(fmt.Sprintf("variant_stock_%d", r.id), s)
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/shop/products/%d", id), form); err != nil {
		return err
	}
	return w.redirectedTo(fmt.Sprintf("/admin/shop/products/%d?saved=1", id))
}

func (w *world) saveProductSimple(name, price, stock string) error {
	return w.saveProduct(name, price, stock, nil)
}

func (w *world) saveProductWithSize(name, price, stock, size, sizePrice string) error {
	return w.saveProduct(name, price, stock, map[string]string{size: sizePrice})
}

func registerPricing(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the shop has the product "([^"]*)" priced "([^"]*)" with no sizes and stock (\d+)$`, w.shopHasSimple)
	sc.Step(`^the owner saves the product "([^"]*)" with price "([^"]*)" and stock "([^"]*)"$`, w.saveProductSimple)
	sc.Step(`^the owner saves the product "([^"]*)" with price "([^"]*)" and stock "([^"]*)" and the size "([^"]*)" priced "([^"]*)"$`, w.saveProductWithSize)
	sc.Step(`^a visitor adds (\d+) of "([^"]*)" to the cart$`, func(qty int, name string) error {
		return w.addToCart(qty, name, "")
	})
}
