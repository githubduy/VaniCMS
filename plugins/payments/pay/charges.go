package pay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// Charge is one payment a module asked for about one of its records. The module never sees the provider keys, and the
// payer never sees the module's records, only the link the owner gave them.
type Charge struct {
	ID, Owner, OwnerRef, Token, Method, Currency, Description, ReturnPath string
	Amount                                                                int64 // minor units
	Decimals                                                              int
	Status, ProviderRef                                                   string
	Announced                                                             bool
}

// requestData is the payload of the "payment.requested" event.
type requestData struct {
	Owner       string `json:"owner"`
	Ref         string `json:"ref"`
	Token       string `json:"token"`
	Method      string `json:"method"`
	Amount      int64  `json:"amount"`
	Decimals    int    `json:"decimals"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	ReturnPath  string `json:"return_path"`
}

// check returns why a request cannot be recorded, or "" when it can.
func (in requestData) check() string {
	switch {
	case in.Owner == "" || in.Ref == "":
		return "no owner or record"
	case len(in.Token) < 16:
		return "token too short"
	case in.Method != "card" && in.Method != "paypal":
		return "unknown method"
	case in.Amount <= 0:
		return "amount must be positive"
	case in.Decimals < 0 || in.Decimals > 3:
		return "bad number of decimals"
	case in.Currency == "":
		return "no currency"
	case !strings.HasPrefix(in.ReturnPath, "/") || strings.HasPrefix(in.ReturnPath, "//"):
		return "return path must stay on this site"
	}
	return ""
}

// requested records a payment a module asked for. A request repeated for the same record changes nothing, so a module
// may send it again after a restart. A request that is refused is logged and dropped, not sent again.
func (s *Service) requested(payload json.RawMessage) (any, error) {
	var in requestData
	if err := json.Unmarshal(payload, &in); err != nil {
		log.Printf("payments: request not read: %v", err)
		return nil, nil
	}
	if why := in.check(); why != "" {
		log.Printf("payments: request for %s/%s refused: %s", in.Owner, in.Ref, why)
		return nil, nil
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(context.Background(), `INSERT OR IGNORE INTO payments_charges
		(id, owner, owner_ref, token, method, amount, decimals, currency, description, return_path)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Owner, in.Ref, in.Token, in.Method, in.Amount, in.Decimals, in.Currency, in.Description, in.ReturnPath)
	return nil, err
}

// charge loads the charge that matches the condition.
func (s *Service) charge(ctx context.Context, where string, args ...any) (Charge, error) {
	var c Charge
	var announced int
	err := s.DB.QueryRowContext(ctx, `SELECT id, owner, owner_ref, token, method, currency, description, return_path,
		amount, decimals, status, provider_ref, announced FROM payments_charges WHERE `+where, args...).
		Scan(&c.ID, &c.Owner, &c.OwnerRef, &c.Token, &c.Method, &c.Currency, &c.Description, &c.ReturnPath,
			&c.Amount, &c.Decimals, &c.Status, &c.ProviderRef, &announced)
	c.Announced = announced == 1
	return c, err
}

// markPaid records a confirmed payment once, then tells the owner once. If telling the owner fails, the next
// confirmation tries again, so a payment is never lost between the provider and the owner.
func (s *Service) markPaid(ctx context.Context, c Charge, providerRef string) error {
	if c.Status == "open" {
		if _, err := s.DB.ExecContext(ctx, `UPDATE payments_charges SET status = 'paid', paid_at = datetime('now'), provider_ref = ?
			WHERE id = ? AND status = 'open'`, providerRef, c.ID); err != nil {
			return err
		}
		c.Status, c.ProviderRef = "paid", providerRef
	}
	if c.Announced {
		return nil
	}
	return s.announce(ctx, c)
}

// announce gives the owner the paid event. The charge id is the event key, so a repeated announcement is not handled twice.
func (s *Service) announce(ctx context.Context, c Charge) error {
	err := sdk.EmitOnce("paid:"+c.ID, "payment.paid", map[string]any{"owner": c.Owner, "ref": c.OwnerRef,
		"method": c.Method, "provider_ref": c.ProviderRef, "amount": c.Amount, "currency": c.Currency})
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE payments_charges SET announced = 1 WHERE id = ?`, c.ID)
	return err
}

// reference is what the providers see for a charge: the owner and its record, so a confirmation names the record it pays.
func reference(c Charge) string { return c.Owner + ":" + c.OwnerRef }

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
