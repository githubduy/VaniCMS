package pay

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

// Config holds the provider keys. They are stored in the settings table under owner "payments" and are never shown
// again once saved: the admin page only shows that each one is set.
type Config struct {
	StripeKey, StripeHook  string // Stripe secret key and the webhook signing secret
	PayPalID, PayPalSecret string // PayPal REST app credentials
	PayPalMode             string // sandbox | live
	PayPalHook             string // ID of the PayPal webhook for this app; its events confirm payments
}

// Method is a way to pay that can take money now. Currencies lists the codes it accepts; empty means any.
type Method struct {
	Method     string   `json:"method"`
	Currencies []string `json:"currencies,omitempty"`
}

// methodsKey holds the ready methods as JSON. Other modules read it, read-only, to decide what to offer, so they
// never need the keys themselves.
const methodsKey = "methods"

// secretKeys are the settings the module encrypts with its own key. The other settings are not secret.
var secretKeys = []string{"stripe_key", "stripe_webhook", "paypal_secret"}

// LoadConfig reads the provider keys, decrypting the secrets with the module's key.
func LoadConfig(ctx context.Context, db *sql.DB, key []byte) (Config, error) {
	v := map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM settings WHERE owner = 'payments'`)
	if err != nil {
		return Config{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, val string
		if err := rows.Scan(&k, &val); err != nil {
			return Config{}, err
		}
		v[k] = val
	}
	if err := rows.Err(); err != nil {
		return Config{}, err
	}
	for _, k := range secretKeys {
		plain, err := open(key, v[k])
		if err != nil {
			return Config{}, err
		}
		v[k] = plain
	}
	return Config{StripeKey: v["stripe_key"], StripeHook: v["stripe_webhook"],
		PayPalID: v["paypal_id"], PayPalSecret: v["paypal_secret"], PayPalMode: v["paypal_mode"],
		PayPalHook: v["paypal_webhook"]}, nil
}

// SaveConfig writes the keys, encrypting the secrets, and publishes the methods they make ready, in one transaction.
func SaveConfig(ctx context.Context, db *sql.DB, key []byte, c Config) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	values := map[string]string{"stripe_key": c.StripeKey, "stripe_webhook": c.StripeHook,
		"paypal_id": c.PayPalID, "paypal_secret": c.PayPalSecret, "paypal_mode": paypalMode(c),
		"paypal_webhook": c.PayPalHook}
	for _, k := range secretKeys {
		enc, err := seal(key, values[k])
		if err != nil {
			return err
		}
		values[k] = enc
	}
	for k, val := range values {
		if err := putSetting(ctx, tx, k, val); err != nil {
			return err
		}
	}
	if err := publishMethods(ctx, tx, c); err != nil {
		return err
	}
	return tx.Commit()
}

// Publish writes the ready methods from the keys already saved. The module runs it at start.
func (s *Service) Publish(ctx context.Context) error {
	c, err := LoadConfig(ctx, s.DB, s.Key)
	if err != nil {
		return err
	}
	return publishMethods(ctx, s.DB, c)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func putSetting(ctx context.Context, ex execer, key, val string) error {
	_, err := ex.ExecContext(ctx, `INSERT INTO settings (owner, key, value) VALUES ('payments', ?, ?)
		ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`, key, val)
	return err
}

func publishMethods(ctx context.Context, ex execer, c Config) error {
	b, err := json.Marshal(c.Ready())
	if err != nil {
		return err
	}
	return putSetting(ctx, ex, methodsKey, string(b))
}

// Ready lists the methods the keys make usable. A method with no key is left out.
func (c Config) Ready() []Method {
	var out []Method
	if strings.HasPrefix(c.StripeKey, "sk_") || strings.HasPrefix(c.StripeKey, "rk_") {
		out = append(out, Method{Method: "card"})
	}
	if c.PayPalID != "" && c.PayPalSecret != "" {
		out = append(out, Method{Method: "paypal", Currencies: paypalList()})
	}
	return out
}

// usable reports whether a method can take money in the currency now.
func (c Config) usable(method, currency string) bool {
	for _, m := range c.Ready() {
		if m.Method == method && (len(m.Currencies) == 0 || slices.Contains(m.Currencies, currency)) {
			return true
		}
	}
	return false
}

// paypalMode is "live" only when the owner chose it; anything else uses the sandbox.
func paypalMode(c Config) string {
	if c.PayPalMode == "live" {
		return "live"
	}
	return "sandbox"
}
