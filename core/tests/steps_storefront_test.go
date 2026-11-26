package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

// Steps for the storefront front page, featured products, staff notes and copying a product
// (features/shop_extras.feature).

func (w *world) productIDNamed(name string) (int64, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT id FROM shop_products WHERE name = ?`, name).Scan(&id)
	return id, err
}

func (w *world) orderIDFromURL() (int64, error) {
	u, err := url.Parse(w.orderURL)
	if err != nil {
		return 0, err
	}
	code := strings.TrimPrefix(u.Path, "/shop/order/")
	var id int64
	err = w.app.DB.QueryRow(`SELECT id FROM shop_orders WHERE code = ?`, code).Scan(&id)
	return id, err
}

func (w *world) productIsFeatured(name string) error {
	_, err := w.app.DB.Exec(`UPDATE shop_products SET featured = 1 WHERE name = ?`, name)
	return err
}

func (w *world) ownerWritesNote(note string) error {
	id, err := w.orderIDFromURL()
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/shop/orders/%d/note", id), url.Values{"note": {note}}); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func (w *world) visitorCannotSeeOnOrder(text string) error {
	if err := w.do(w.visitorClient(), "GET", w.orderURL, nil); err != nil {
		return err
	}
	if strings.Contains(w.body, text) {
		return fmt.Errorf("the customer sees %q", text)
	}
	return nil
}

func (w *world) ownerSeesNoteInAdmin(text string) error {
	id, err := w.orderIDFromURL()
	if err != nil {
		return err
	}
	return w.getWith(w.client, fmt.Sprintf("/admin/shop/orders/%d", id), 200, text)
}

func (w *world) ownerCopiesProduct(name string) error {
	id, err := w.productIDNamed(name)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/shop/products/%d/duplicate", id), nil); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func (w *world) draftProductExists(name string) error {
	var n int
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM shop_products WHERE name = ? AND status = 'draft'`, name).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%d draft products named %q", n, name)
	}
	return nil
}

func registerStorefront(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the product "([^"]*)" is featured$`, w.productIsFeatured)
	sc.Step(`^the owner writes the private note "([^"]*)" on the order$`, w.ownerWritesNote)
	sc.Step(`^the visitor does not see "([^"]*)" on the order page$`, w.visitorCannotSeeOnOrder)
	sc.Step(`^the owner sees "([^"]*)" on the order in the admin$`, w.ownerSeesNoteInAdmin)
	sc.Step(`^the owner copies the product "([^"]*)"$`, w.ownerCopiesProduct)
	sc.Step(`^there is a draft product "([^"]*)"$`, w.draftProductExists)
}
