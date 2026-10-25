package tests

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/cucumber/godog"
)

// shopHasInCategory creates a published product without options in a category, for the browsing scenarios.
func (w *world) shopHasInCategory(name, price, category string, stock int) error {
	form := url.Values{"name": {name}, "price": {price}, "category": {category}, "stock": {strconv.Itoa(stock)}, "action": {"publish"}}
	if err := w.postProduct(w.client, "", form); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func registerShopBrowse(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the shop has the product "([^"]*)" priced "([^"]*)" in category "([^"]*)" with no sizes and stock (\d+)$`, w.shopHasInCategory)
}
