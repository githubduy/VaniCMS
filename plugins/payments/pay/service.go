// Package pay is the Payments module: card (Visa, Mastercard through Stripe) and PayPal payments for any module.
//
// A module asks for a payment with the event "payment.requested" and sends the payer to POST /pay/{owner}/{ref}/start
// with the token the module chose. The payer pays on the provider's page and comes back to /pay/{owner}/{ref}/return.
// When the provider confirms, the module gets the event "payment.paid". The payer never sees the module's records,
// and the module never sees the keys. The ready methods are published in the settings table (owner "payments",
// key "methods") so a module can show only what can be paid now.
package pay

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Service is the payments module. Key is the module's own key for the provider secrets; see LoadKey.
type Service struct {
	DB  *sql.DB
	Key []byte
}

// Register adds the routes, the admin entry, the migrations and the hooks.
func (s *Service) Register(p *sdk.Plugin) {
	for name, text := range Migrations {
		p.Migration(name, text)
	}
	p.Translations(Strings)
	p.AdminLinkFor(sdk.CapManageSettings, "payments.admin.title", "/admin/payments/settings")
	p.OnHook("payment.requested", s.requested)
	p.Handle("POST /pay/{owner}/{ref}/start", s.start)
	p.Handle("GET /pay/{owner}/{ref}/return", s.back)
	// Stripe posts JSON without the form token; the handler checks the Stripe signature instead.
	p.Webhook("POST /pay/stripe/webhook", s.stripeWebhook)
	// PayPal's events are checked with PayPal's verify API, the same way: no form token.
	p.Webhook("POST /pay/paypal/webhook", s.paypalWebhook)
	p.Handle("GET /admin/payments/settings", s.admin(sdk.CapManageSettings, s.settings))
	p.Handle("POST /admin/payments/settings", s.admin(sdk.CapManageSettings, s.settings))
}

// payer loads the charge a payer's link points at, only when the link's token matches.
func (s *Service) payer(r *http.Request) (Charge, bool) {
	c, err := s.charge(r.Context(), `owner = ? AND owner_ref = ?`, r.PathValue("owner"), r.PathValue("ref"))
	if err != nil || subtle.ConstantTimeCompare([]byte(c.Token), []byte(r.URL.Query().Get("t"))) != 1 {
		return c, false
	}
	return c, true
}

// start opens the provider's payment page for an open charge and sends the payer there.
func (s *Service) start(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := s.payer(r)
	if !ok || c.Status != "open" {
		http.NotFound(w, r)
		return
	}
	cfg, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil || !cfg.usable(c.Method, c.Currency) {
		redirectBack(w, r, c, true)
		return
	}
	base := siteBase(r)
	var next, ref string
	if c.Method == "card" {
		next, ref, err = stripeStart(ctx, cfg, c, base)
	} else {
		next, ref, err = paypalStart(ctx, cfg, c, base)
	}
	if err == nil {
		_, err = s.DB.ExecContext(ctx, `UPDATE payments_charges SET provider_ref = ? WHERE id = ? AND status = 'open'`, ref, c.ID)
	}
	if err != nil {
		log.Printf("payments: %s for %s/%s not started: %v", c.Method, c.Owner, c.OwnerRef, err)
		redirectBack(w, r, c, true)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// back runs when the payer returns from the provider. The payment is checked with the provider, never by the URL alone.
func (s *Service) back(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := s.payer(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	cfg, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil {
		redirectBack(w, r, c, true)
		return
	}
	if c.Status == "open" {
		paid, ref, err := s.confirm(ctx, cfg, c, r)
		if err != nil || !paid {
			if err != nil {
				log.Printf("payments: %s for %s/%s not confirmed: %v", c.Method, c.Owner, c.OwnerRef, err)
			}
			redirectBack(w, r, c, true)
			return
		}
		c.ProviderRef = ref
	}
	if err := s.markPaid(ctx, c, c.ProviderRef); err != nil {
		log.Printf("payments: %s/%s paid but not recorded: %v", c.Owner, c.OwnerRef, err)
		redirectBack(w, r, c, true)
		return
	}
	redirectBack(w, r, c, false)
}

// confirm asks the provider whether the payer paid, using the reference the payer's return link carries.
func (s *Service) confirm(ctx context.Context, cfg Config, c Charge, r *http.Request) (bool, string, error) {
	if c.Method == "card" {
		session := r.URL.Query().Get("session_id")
		if session == "" || session != c.ProviderRef {
			return false, "", errors.New("session does not match")
		}
		paid, err := stripeConfirm(ctx, cfg, c, session)
		return paid, session, err
	}
	order := r.URL.Query().Get("token")
	if order == "" || order != c.ProviderRef {
		return false, "", errors.New("order does not match")
	}
	paid, err := paypalCapture(ctx, cfg, c, order)
	return paid, order, err
}

// stripeWebhook accepts the signed event Stripe sends when a checkout is paid. A charge that is not recorded yet
// answers 503, so Stripe sends the event again later.
func (s *Service) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cfg, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil {
		http.Error(w, "settings", http.StatusInternalServerError)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || cfg.StripeHook == "" || !validStripeSignature(body, r.Header.Get("Stripe-Signature"), cfg.StripeHook, time.Now()) {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	var ev struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID                string `json:"id"`
				ClientReferenceID string `json:"client_reference_id"`
				PaymentStatus     string `json:"payment_status"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad event", http.StatusBadRequest)
		return
	}
	obj := ev.Data.Object
	owner, ref, found := strings.Cut(obj.ClientReferenceID, ":")
	if ev.Type == "checkout.session.completed" && obj.PaymentStatus == "paid" && found {
		c, err := s.charge(ctx, `owner = ? AND owner_ref = ? AND method = 'card'`, owner, ref)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			http.Error(w, "not recorded yet", http.StatusServiceUnavailable)
			return
		case err != nil:
			http.Error(w, "could not read", http.StatusInternalServerError)
			return
		}
		if err := s.markPaid(ctx, c, obj.ID); err != nil {
			http.Error(w, "could not record", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

// redirectBack sends the payer to the page the owner gave them. A payment that did not go through comes back marked failed.
func redirectBack(w http.ResponseWriter, r *http.Request, c Charge, failed bool) {
	dest := c.ReturnPath
	if failed {
		if u, err := url.Parse(dest); err == nil {
			q := u.Query()
			q.Set("pay", "failed")
			u.RawQuery = q.Encode()
			dest = u.String()
		}
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// returnLink is the path, on this site, that the providers send the payer back to.
func returnLink(c Charge) string {
	return "/pay/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.OwnerRef) + "/return?t=" + url.QueryEscape(c.Token)
}

// siteBase is the address the payer's browser uses for this site, for the provider's return links.
func siteBase(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// admin checks the capability a page needs. The core checks it as well, before the request reaches the module.
func (s *Service) admin(capability string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sdk.CanRequest(r, capability) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
