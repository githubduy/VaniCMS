package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

// Steps for coupons and shipping fees (features/shop_coupons.feature).

func (w *world) addCoupon(kind, code, amount, expires, maxUses string) error {
	form := url.Values{"code": {code}, "kind": {kind}, "amount": {amount}, "expires_at": {expires}, "max_uses": {maxUses}, "active": {"1"}}
	if err := w.do(w.client, "POST", "/admin/shop/coupons", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/shop/coupons?saved=1")
}

func (w *world) storeShipping(fee, freeFrom string) error {
	return w.saveStore(url.Values{"currency": {"VND"}, "cod": {"1"}, "shipping_fee": {fee}, "free_ship_from": {freeFrom}})
}

// checkoutWithCoupon places an order with a coupon code. A refused order leaves the response for the refusal step.
func (w *world) checkoutWithCoupon(name, phone, address, pay, code string) error {
	err := w.do(w.visitorClient(), "POST", "/shop/checkout", url.Values{"name": {name}, "phone": {phone}, "address": {address}, "payment": {pay}, "coupon": {code}})
	if err == nil && w.last.StatusCode == http.StatusSeeOther {
		w.orderURL = w.last.Header.Get("Location")
	}
	return err
}

func (w *world) checkoutRefused(text string) error {
	if err := w.status(http.StatusUnprocessableEntity); err != nil {
		return err
	}
	if !strings.Contains(w.body, text) {
		return fmt.Errorf("body does not contain %q", text)
	}
	return nil
}

func registerCoupons(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner adds the (percent|fixed) coupon "([^"]*)" worth "([^"]*)"$`, func(k, c, a string) error { return w.addCoupon(k, c, a, "", "0") })
	sc.Step(`^the owner adds the (percent|fixed) coupon "([^"]*)" worth "([^"]*)" expiring "([^"]*)"$`, func(k, c, a, e string) error { return w.addCoupon(k, c, a, e, "0") })
	sc.Step(`^the owner adds the (percent|fixed) coupon "([^"]*)" worth "([^"]*)" usable (\d+) times?$`, func(k, c, a string, n int) error {
		return w.addCoupon(k, c, a, "", fmt.Sprint(n))
	})
	sc.Step(`^the store charges shipping of "([^"]*)" free from "([^"]*)"$`, w.storeShipping)
	sc.Step(`^the visitor checks out as "([^"]*)" phone "([^"]*)" address "([^"]*)" paying "([^"]*)" with the coupon "([^"]*)"$`, w.checkoutWithCoupon)
	sc.Step(`^the checkout refuses the order with "([^"]*)"$`, w.checkoutRefused)
}
