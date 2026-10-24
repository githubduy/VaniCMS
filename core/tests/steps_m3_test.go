package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) visitorClient() *http.Client {
	if w.visitor == nil {
		w.visitor = newClient()
	}
	return w.visitor
}

func (w *world) shopHasProduct(name, price, sizes string, stock int) error {
	form := url.Values{"name": {name}, "price": {price}, "option1_name": {"Size"}, "option1_values": {sizes},
		"stock": {fmt.Sprint(stock)}, "action": {"publish"}}
	if err := w.postProduct(w.client, "", form); err != nil {
		return err
	}
	if w.last.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("save: %d %s", w.last.StatusCode, w.body)
	}
	return nil
}

func (w *world) variantID(name, size string) (int64, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT v.id FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE p.name = ? AND v.label = ?`, name, size).Scan(&id)
	return id, err
}

func (w *world) addToCart(qty int, name, size string) error {
	id, err := w.variantID(name, size)
	if err != nil {
		return err
	}
	if err := w.do(w.visitorClient(), "POST", "/shop/cart/add", url.Values{"variant": {fmt.Sprint(id)}, "qty": {fmt.Sprint(qty)}}); err != nil {
		return err
	}
	return w.redirectedTo("/shop/cart")
}

func (w *world) checkoutAs(name, phone, address, pay string) error {
	err := w.do(w.visitorClient(), "POST", "/shop/checkout", url.Values{"name": {name}, "phone": {phone}, "address": {address}, "payment": {pay}})
	if err == nil && w.last.StatusCode == http.StatusSeeOther {
		w.orderURL = w.last.Header.Get("Location")
	}
	return err
}

func (w *world) orderPageContains(text string) error {
	if w.orderURL == "" {
		return fmt.Errorf("no order placed (status %d: %s)", w.last.StatusCode, w.body)
	}
	return w.getWith(w.visitorClient(), w.orderURL, 200, text)
}

func (w *world) getWith(c *http.Client, p string, code int, want string) error {
	if err := w.do(c, "GET", p, nil); err != nil {
		return err
	}
	if err := w.status(code); err != nil {
		return err
	}
	if !strings.Contains(w.body, want) {
		return fmt.Errorf("body does not contain %q:\n%s", want, w.body)
	}
	return nil
}

func (w *world) orderTotal(t string) error { return w.orderPageContains("Total: " + t) }

func (w *world) stockIs(name, size string, n int) error {
	var got int
	err := w.app.DB.QueryRow(`SELECT CASE WHEN v.options = '{}' THEN p.stock ELSE COALESCE(v.stock_override, p.stock) END FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE p.name = ? AND v.label = ?`, name, size).Scan(&got)
	if err != nil {
		return err
	}
	if got != n {
		return fmt.Errorf("stock %d", got)
	}
	return nil
}

func (w *world) ownerSeesNew(n int) error {
	return w.getWith(w.client, "/admin/shop/orders", 200, fmt.Sprintf("%d new", n))
}

func (w *world) saveStore(form url.Values) error {
	if form.Get("name") == "" {
		form.Set("name", "Test shop")
	}
	if form.Get("country") == "" {
		form.Set("country", "VN")
	}
	if err := w.do(w.client, "POST", "/admin/shop/settings", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/shop/settings?saved=1")
}

func (w *world) storeBank(bin, account, holder string) error {
	return w.saveStore(url.Values{"currency": {"VND"}, "cod": {"1"}, "bank": {"1"}, "bank_bin": {bin}, "bank_account": {account}, "bank_holder": {holder}})
}

func (w *world) storeCurrency(code string) error {
	return w.saveStore(url.Values{"currency": {code}, "cod": {"1"}})
}

func (w *world) qrIsPNG() error {
	u, _ := url.Parse(w.orderURL)
	if err := w.do(w.visitorClient(), "GET", u.Path+"/qr.png?"+u.RawQuery, nil); err != nil {
		return err
	}
	if w.last.StatusCode != 200 || w.last.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(w.body, "\x89PNG") {
		return fmt.Errorf("status %d type %q", w.last.StatusCode, w.last.Header.Get("Content-Type"))
	}
	return nil
}

func (w *world) ownerSetsStatus(status string) error {
	var id int64
	if err := w.app.DB.QueryRow(`SELECT id FROM shop_orders ORDER BY id DESC LIMIT 1`).Scan(&id); err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/shop/orders/%d/status", id), url.Values{"status": {status}}); err != nil {
		return err
	}
	return w.redirectedTo(fmt.Sprintf("/admin/shop/orders/%d", id))
}

func (w *world) strangerOpensOrder() error {
	u, _ := url.Parse(w.orderURL)
	if err := w.do(newClient(), "GET", u.Path, nil); err != nil {
		return err
	}
	return w.status(404)
}

func registerM3(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the shop has the product "([^"]*)" priced "([^"]*)" with sizes "([^"]*)" and stock (\d+)$`, w.shopHasProduct)
	sc.Step(`^a visitor adds (\d+) of "([^"]*)" size "([^"]*)" to the cart$`, w.addToCart)
	sc.Step(`^the visitor checks out as "([^"]*)" phone "([^"]*)" address "([^"]*)" paying "([^"]*)"$`, w.checkoutAs)
	sc.Step(`^the visitor sees the order page containing "([^"]*)"$`, w.orderPageContains)
	sc.Step(`^the order total is "([^"]*)"$`, w.orderTotal)
	sc.Step(`^the stock of "([^"]*)" size "([^"]*)" is (\d+)$`, w.stockIs)
	sc.Step(`^the owner sees (\d+) new order in the admin$`, w.ownerSeesNew)
	sc.Step(`^the store pays by bank transfer to bank "([^"]*)" account "([^"]*)" holder "([^"]*)"$`, w.storeBank)
	sc.Step(`^the order QR code is a PNG image$`, w.qrIsPNG)
	sc.Step(`^the owner sets the order status to "([^"]*)"$`, w.ownerSetsStatus)
	sc.Step(`^another visitor opening the order without its link gets 404$`, w.strangerOpensOrder)
	sc.Step(`^the store currency is "([^"]*)"$`, w.storeCurrency)
}
