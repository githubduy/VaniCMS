package pay

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
)

// paypalEvent is the part of a PayPal webhook event this module reads. For CHECKOUT.ORDER.APPROVED the resource is the
// order; for PAYMENT.CAPTURE.COMPLETED it is the capture, which names its order in supplementary_data.
type paypalEvent struct {
	EventType string `json:"event_type"`
	Resource  struct {
		ID       string `json:"id"`
		CustomID string `json:"custom_id"`
		Units    []struct {
			CustomID string `json:"custom_id"`
		} `json:"purchase_units"`
		Supplementary struct {
			Related struct {
				OrderID string `json:"order_id"`
			} `json:"related_ids"`
		} `json:"supplementary_data"`
	} `json:"resource"`
}

// order returns the PayPal order id and the charge id an event is about, or empty strings when it is not about a charge.
func (ev paypalEvent) order() (orderID, chargeID string) {
	switch ev.EventType {
	case "CHECKOUT.ORDER.APPROVED":
		orderID = ev.Resource.ID
	case "PAYMENT.CAPTURE.COMPLETED":
		orderID = ev.Resource.Supplementary.Related.OrderID
	default:
		return "", ""
	}
	chargeID = ev.Resource.CustomID
	if len(ev.Resource.Units) > 0 && ev.Resource.Units[0].CustomID != "" {
		chargeID = ev.Resource.Units[0].CustomID
	}
	return orderID, chargeID
}

// paypalWebhook accepts the signed events PayPal sends for this app. When a buyer approves an order and never comes
// back to the site, the approval event is what captures the payment. Each event is checked with PayPal before it is
// used; a charge that is not ready yet answers 503 so PayPal sends the event again later.
func (s *Service) paypalWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cfg, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil {
		http.Error(w, "settings", http.StatusInternalServerError)
		return
	}
	if cfg.PayPalHook == "" || cfg.PayPalID == "" || cfg.PayPalSecret == "" {
		http.Error(w, "paypal webhook not set up", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || !json.Valid(body) {
		http.Error(w, "bad event", http.StatusBadRequest)
		return
	}
	ok, err := paypalVerify(ctx, cfg, r.Header, body)
	if err != nil {
		log.Printf("payments: paypal webhook not verified: %v", err)
		http.Error(w, "verify", http.StatusServiceUnavailable)
		return
	}
	if !ok {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	var ev paypalEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad event", http.StatusBadRequest)
		return
	}
	orderID, chargeID := ev.order()
	if orderID == "" || chargeID == "" {
		w.WriteHeader(http.StatusOK) // an event this module does not use
		return
	}
	status, err := s.confirmPayPalEvent(ctx, cfg, ev.EventType, orderID, chargeID)
	if err != nil {
		log.Printf("payments: paypal event %s for charge %s: %v", ev.EventType, chargeID, err)
	}
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// confirmPayPalEvent records the payment for a verified event, capturing the order first when the approval is the
// only sign of it. It returns the status the webhook should answer.
func (s *Service) confirmPayPalEvent(ctx context.Context, cfg Config, eventType, orderID, chargeID string) (int, error) {
	c, err := s.charge(ctx, `id = ? AND method = 'paypal'`, chargeID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return http.StatusServiceUnavailable, nil // not recorded yet, or not ours
	case err != nil:
		return http.StatusInternalServerError, err
	}
	if c.ProviderRef == "" {
		return http.StatusServiceUnavailable, nil // the payer's start has not saved the order yet
	}
	if c.ProviderRef != orderID {
		return http.StatusBadRequest, errors.New("order does not match the charge")
	}
	if c.Status == "open" && eventType == "CHECKOUT.ORDER.APPROVED" {
		captured, err := paypalCapture(ctx, cfg, c, orderID)
		if err != nil || !captured {
			return http.StatusServiceUnavailable, err
		}
	}
	if err := s.markPaid(ctx, c, orderID); err != nil {
		return http.StatusInternalServerError, err
	}
	return http.StatusOK, nil
}

// paypalVerify asks PayPal whether the event really came from it, with the signature headers PayPal sent.
func paypalVerify(ctx context.Context, cfg Config, h http.Header, body []byte) (bool, error) {
	for _, name := range []string{"PAYPAL-AUTH-ALGO", "PAYPAL-CERT-URL", "PAYPAL-TRANSMISSION-ID",
		"PAYPAL-TRANSMISSION-SIG", "PAYPAL-TRANSMISSION-TIME"} {
		if h.Get(name) == "" {
			return false, nil
		}
	}
	token, err := paypalToken(ctx, cfg)
	if err != nil {
		return false, err
	}
	payload, err := json.Marshal(map[string]any{
		"auth_algo":         h.Get("PAYPAL-AUTH-ALGO"),
		"cert_url":          h.Get("PAYPAL-CERT-URL"),
		"transmission_id":   h.Get("PAYPAL-TRANSMISSION-ID"),
		"transmission_sig":  h.Get("PAYPAL-TRANSMISSION-SIG"),
		"transmission_time": h.Get("PAYPAL-TRANSMISSION-TIME"),
		"webhook_id":        cfg.PayPalHook,
		"webhook_event":     json.RawMessage(body),
	})
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		paypalAPIs[paypalMode(cfg)]+"/v1/notifications/verify-webhook-signature", strings.NewReader(string(payload)))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	var got struct {
		Status string `json:"verification_status"`
	}
	if err := payCall(req, &got); err != nil {
		return false, err
	}
	return got.Status == "SUCCESS", nil
}
