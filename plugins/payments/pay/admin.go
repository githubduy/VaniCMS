package pay

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed templates/*.html
var tplFS embed.FS

var tpl = template.Must(template.New("").Funcs(template.FuncMap{"t": T}).ParseFS(tplFS, "templates/*.html"))

// settings shows the provider keys and saves them. A secret left blank keeps the saved one, and a saved secret is never
// written back into the page.
func (s *Service) settings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	prev, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil {
		http.Error(w, "Could not load the settings", http.StatusInternalServerError)
		return
	}
	data := map[string]any{"L": sdk.Locale(r), "Cfg": prev, "Saved": r.URL.Query().Get("saved") == "1",
		"Webhook": siteBase(r) + "/pay/stripe/webhook", "PayPalWebhook": siteBase(r) + "/pay/paypal/webhook"}
	if r.Method == http.MethodPost {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		cfg := Config{
			StripeKey:    keepIfBlank(f("stripe_key"), prev.StripeKey),
			StripeHook:   keepIfBlank(f("stripe_webhook"), prev.StripeHook),
			PayPalID:     f("paypal_id"),
			PayPalSecret: keepIfBlank(f("paypal_secret"), prev.PayPalSecret),
			PayPalMode:   f("paypal_mode"),
			PayPalHook:   f("paypal_webhook"),
		}
		cfg.PayPalMode = paypalMode(cfg)
		var errs []string
		if cfg.StripeKey != "" && !strings.HasPrefix(cfg.StripeKey, "sk_") && !strings.HasPrefix(cfg.StripeKey, "rk_") {
			errs = append(errs, "payments.err.stripekey")
		}
		if (cfg.PayPalID == "") != (cfg.PayPalSecret == "") {
			errs = append(errs, "payments.err.paypal")
		}
		if len(errs) == 0 {
			if err := SaveConfig(ctx, s.DB, s.Key, cfg); err != nil {
				http.Error(w, "Could not save", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/admin/payments/settings?saved=1", http.StatusSeeOther)
			return
		}
		data["Cfg"], data["Errors"] = cfg, errs
		render(w, http.StatusUnprocessableEntity, data)
		return
	}
	render(w, http.StatusOK, data)
}

func render(w http.ResponseWriter, status int, data map[string]any) {
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "settings", data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func keepIfBlank(v, saved string) string {
	if v == "" {
		return saved
	}
	return v
}
