package tests

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// ownerAddsPart saves a product with a product code, a unit of sale and a spec sheet. The spec sheet is written on one
// line with ";" between rows, so a scenario can read it on one line.
func (w *world) ownerAddsPart(name, code, unit, price, specs string) error {
	form := url.Values{"name": {name}, "price": {price}, "category": {"Fasteners"}, "stock": {strconv.Itoa(5)},
		"action": {"publish"}, "sku": {code}, "unit": {unit}, "specs": {strings.ReplaceAll(specs, "; ", "\n")}}
	if err := w.postProduct(w.client, "", form); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func registerShopSpecs(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner adds the part "([^"]*)" with code "([^"]*)" sold per "([^"]*)" priced "([^"]*)" and the specs "([^"]*)"$`, w.ownerAddsPart)
}

// ownerAddsTiered saves a product with bulk prices written as "quantity: price" steps separated by ";".
func (w *world) ownerAddsTiered(name, price, stock, tiers string) error {
	form := url.Values{"name": {name}, "price": {price}, "category": {"Fasteners"}, "stock": {stock},
		"action": {"publish"}, "tiers": {strings.ReplaceAll(tiers, "; ", "\n")}}
	if err := w.postProduct(w.client, "", form); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func registerShopTiers(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner adds the product "([^"]*)" priced "([^"]*)" with stock "([^"]*)" and the bulk prices "([^"]*)"$`, w.ownerAddsTiered)
}

// visitorCartShows checks the visitor's own cart page, the one the items were added to.
func (w *world) visitorCartShows(text string) error {
	return w.getWith(w.visitorClient(), "/shop/cart", http.StatusOK, text)
}

func registerVisitorCart(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the visitor's cart shows "([^"]*)"$`, w.visitorCartShows)
}
