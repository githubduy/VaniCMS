package tests

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
)

// Steps for card and PayPal payments (features/shop_payments.feature). The shop asks the Payments plugin for a payment,
// and no test calls a real provider: the card confirmation is a webhook signed here with the scheme Stripe uses.

// storeCards saves the Stripe keys in the Payments settings, then turns cards on in the shop (the shop refuses cards
// until the Payments plugin can take them).
func (w *world) storeCards(key, secret string) error {
	if err := w.savePayments(url.Values{"stripe_key": {key}, "stripe_webhook": {secret}}); err != nil {
		return err
	}
	return w.saveStore(url.Values{"currency": {"VND"}, "cod": {"1"}, "card": {"1"}})
}

// savePayments posts the Payments settings page, as the owner's browser does.
func (w *world) savePayments(form url.Values) error {
	if err := w.do(w.client, "POST", "/admin/payments/settings", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/payments/settings?saved=1")
}

func (w *world) checkoutDoesNotOffer(text string) error {
	if err := w.do(w.visitorClient(), "GET", "/shop/checkout", nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if strings.Contains(w.body, text) {
		return fmt.Errorf("checkout offers %q", text)
	}
	return nil
}

func (w *world) orderPageWithout(text string) error {
	if w.orderURL == "" {
		return fmt.Errorf("no order placed")
	}
	if err := w.do(w.visitorClient(), "GET", w.orderURL, nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if strings.Contains(w.body, text) {
		return fmt.Errorf("order page contains %q", text)
	}
	return nil
}

// stripeConfirms posts the signed checkout.session.completed event for the placed order, as Stripe does, and waits
// until the shop shows the order as paid. The Payments plugin hands the confirmation to the shop, so that takes a moment.
func (w *world) stripeConfirms(secret string) error {
	if err := w.stripeSends(secret, "paid"); err != nil {
		return err
	}
	if w.last.StatusCode != http.StatusOK {
		return nil // a refused event changes nothing; the next step checks the answer
	}
	answer := w.last // the next step checks the webhook's answer, not the order page polled here
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := w.do(w.visitorClient(), "GET", w.orderURL, nil); err != nil {
			return err
		}
		if strings.Contains(w.body, "Paid") || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	w.last = answer
	return nil
}

// stripeSends posts a signed event for the placed order. The payment is recorded by the Payments plugin when the shop
// asks for it, which may come a moment after the checkout, so a 503 ("not recorded yet") is sent again, as Stripe does.
func (w *world) stripeSends(secret, paymentStatus string) error {
	if w.orderURL == "" {
		return fmt.Errorf("no order placed")
	}
	code := strings.TrimPrefix(strings.SplitN(w.orderURL, "?", 2)[0], "/shop/order/")
	body := fmt.Sprintf(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_test_1","client_reference_id":%q,"payment_status":%q}}}`, "shop:"+code, paymentStatus)
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "." + body))
		req, err := http.NewRequest(http.MethodPost, w.srv.URL+"/pay/stripe/webhook", strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
		res, err := w.client.Do(req)
		if err != nil {
			return err
		}
		res.Body.Close()
		w.last = res
		if res.StatusCode != http.StatusServiceUnavailable || time.Now().After(deadline) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func registerPayments(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the store takes cards with the Stripe key "([^"]*)" and webhook secret "([^"]*)"$`, w.storeCards)
	sc.Step(`^the checkout page does not offer "([^"]*)"$`, w.checkoutDoesNotOffer)
	sc.Step(`^the visitor sees the order page without "([^"]*)"$`, w.orderPageWithout)
	sc.Step(`^Stripe confirms the payment of the order signed with "([^"]*)"$`, w.stripeConfirms)
	sc.Step(`^Stripe sends a failed payment for the order signed with "([^"]*)"$`, func(secret string) error {
		return w.stripeSends(secret, "unpaid")
	})
	sc.Step(`^the webhook answers (\d+)$`, func(code int) error { return w.status(code) })
	sc.Step(`^the owner's payment settings show "([^"]*)"$`, w.ownerPaymentsShows)
	sc.Step(`^the owner's payment settings do not show "([^"]*)"$`, w.ownerPaymentsHidesSecret)
}

func (w *world) ownerPaymentsShows(text string) error {
	return w.getWith(w.client, "/admin/payments/settings", http.StatusOK, text)
}

func (w *world) ownerPaymentsHidesSecret(secret string) error {
	if err := w.do(w.client, "GET", "/admin/payments/settings", nil); err != nil {
		return err
	}
	if strings.Contains(w.body, secret) {
		return fmt.Errorf("settings page shows the saved secret")
	}
	return nil
}
