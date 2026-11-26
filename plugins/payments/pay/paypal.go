package pay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// paypalAPIs are variables so the tests can point them at a local fake server.
var (
	paypalAPIs = map[string]string{"sandbox": "https://api-m.sandbox.paypal.com", "live": "https://api-m.paypal.com"}
	payHTTP    = &http.Client{Timeout: 20 * time.Second}
)

// paypalCurrencies are the currency codes PayPal is offered for. Check them against PayPal's current list for the
// merchant's country before going live; PayPal refuses an order in a currency the account lacks.
var paypalCurrencies = map[string]bool{
	"AUD": true, "BRL": true, "CAD": true, "CHF": true, "CZK": true, "DKK": true, "EUR": true, "GBP": true,
	"HKD": true, "HUF": true, "ILS": true, "JPY": true, "MXN": true, "MYR": true, "NOK": true, "NZD": true,
	"PHP": true, "PLN": true, "SEK": true, "SGD": true, "THB": true, "TWD": true, "USD": true,
}

// paypalStart creates a PayPal order for the charge and returns PayPal's approval page and the order id.
func paypalStart(ctx context.Context, cfg Config, c Charge, base string) (string, string, error) {
	if !paypalCurrencies[c.Currency] {
		return "", "", fmt.Errorf("paypal does not take %s", c.Currency)
	}
	token, err := paypalToken(ctx, cfg)
	if err != nil {
		return "", "", err
	}
	body, _ := json.Marshal(map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []map[string]any{{
			"reference_id": c.ID,
			"custom_id":    c.ID,
			"description":  c.Description,
			"amount":       map[string]string{"currency_code": c.Currency, "value": payAmount(c.Amount, c.Decimals)},
		}},
		"application_context": map[string]any{
			"return_url":          base + returnLink(c),
			"cancel_url":          base + c.ReturnPath,
			"user_action":         "PAY_NOW",
			"shipping_preference": "NO_SHIPPING",
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, paypalAPIs[paypalMode(cfg)]+"/v2/checkout/orders", strings.NewReader(string(body)))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PayPal-Request-Id", "charge-"+c.ID)
	var created struct {
		ID    string `json:"id"`
		Links []struct {
			Href string `json:"href"`
			Rel  string `json:"rel"`
		} `json:"links"`
	}
	if err := payCall(req, &created); err != nil {
		return "", "", err
	}
	approve := ""
	for _, l := range created.Links {
		if l.Rel == "payer-action" || l.Rel == "approve" {
			approve = l.Href
		}
	}
	if approve == "" || created.ID == "" {
		return "", "", errors.New("paypal: no approval link")
	}
	return approve, created.ID, nil
}

// paypalCapture captures an approved PayPal order and reports whether PayPal completed it.
func paypalCapture(ctx context.Context, cfg Config, c Charge, order string) (bool, error) {
	token, err := paypalToken(ctx, cfg)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, paypalAPIs[paypalMode(cfg)]+"/v2/checkout/orders/"+url.PathEscape(order)+"/capture", strings.NewReader("{}"))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PayPal-Request-Id", "capture-"+order)
	var got struct {
		Status string `json:"status"`
	}
	if err := payCall(req, &got); err != nil {
		return false, err
	}
	return got.Status == "COMPLETED", nil
}

func paypalToken(ctx context.Context, cfg Config) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, paypalAPIs[paypalMode(cfg)]+"/v1/oauth2/token", strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(cfg.PayPalID, cfg.PayPalSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := payCall(req, &tok); err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}

// payAmount writes minor units as the decimal string PayPal wants, e.g. 12345 cents → "123.45"; VND has no decimals.
func payAmount(minor int64, decimals int) string {
	if decimals == 0 {
		return strconv.FormatInt(minor, 10)
	}
	p := int64(math.Pow10(decimals))
	return fmt.Sprintf("%d.%0*d", minor/p, decimals, minor%p)
}

// payCall sends a request to a provider and decodes the JSON answer. Only the status is reported in errors, never the body.
func payCall(req *http.Request, out any) error {
	res, err := payHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("provider answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// paypalList returns the PayPal currency codes in order, for publishing.
func paypalList() []string {
	out := make([]string, 0, len(paypalCurrencies))
	for code := range paypalCurrencies {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}
