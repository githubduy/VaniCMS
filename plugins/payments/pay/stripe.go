package pay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// stripeAPI is a variable so the tests can point it at a local fake server.
var stripeAPI = "https://api.stripe.com"

// stripeStart opens a Stripe Checkout session for the charge and returns Stripe's payment page and the session id.
// Stripe takes the card; this module never sees a card number.
func stripeStart(ctx context.Context, cfg Config, c Charge, base string) (string, string, error) {
	form := url.Values{
		"mode":                                   {"payment"},
		"client_reference_id":                    {reference(c)},
		"success_url":                            {base + returnLink(c) + "&session_id={CHECKOUT_SESSION_ID}"},
		"cancel_url":                             {base + c.ReturnPath},
		"line_items[0][quantity]":                {"1"},
		"line_items[0][price_data][currency]":    {strings.ToLower(c.Currency)},
		"line_items[0][price_data][unit_amount]": {strconv.FormatInt(c.Amount, 10)},
		"line_items[0][price_data][product_data][name]": {c.Description},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, stripeAPI+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.SetBasicAuth(cfg.StripeKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", "charge-"+c.ID)
	var session struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := payCall(req, &session); err != nil {
		return "", "", err
	}
	return session.URL, session.ID, nil
}

// stripeConfirm asks Stripe whether the session was paid for this charge.
func stripeConfirm(ctx context.Context, cfg Config, c Charge, session string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stripeAPI+"/v1/checkout/sessions/"+url.PathEscape(session), nil)
	if err != nil {
		return false, err
	}
	req.SetBasicAuth(cfg.StripeKey, "")
	var got struct {
		PaymentStatus     string `json:"payment_status"`
		ClientReferenceID string `json:"client_reference_id"`
	}
	if err := payCall(req, &got); err != nil {
		return false, err
	}
	return got.PaymentStatus == "paid" && got.ClientReferenceID == reference(c), nil
}

// validStripeSignature checks the Stripe-Signature header: HMAC-SHA256 of "timestamp.body" with the endpoint secret,
// and a timestamp within five minutes so an old event cannot be replayed.
func validStripeSignature(body []byte, header, secret string, now time.Time) bool {
	var ts int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sigs = append(sigs, v)
		}
	}
	age := now.Unix() - ts
	if ts == 0 || len(sigs) == 0 || age > 300 || age < -300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range sigs {
		if hmac.Equal([]byte(sig), []byte(want)) {
			return true
		}
	}
	return false
}
