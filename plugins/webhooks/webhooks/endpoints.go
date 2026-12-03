package webhooks

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// Errors of the owner's form. Each one's text is the message key the page shows.
var (
	errBadURL     = errors.New("webhooks.err.url")
	errPrivateURL = errors.New("webhooks.err.private")
	errNoEvents   = errors.New("webhooks.err.events")
	errSave       = errors.New("webhooks.err.save")
)

// cgnat is the shared address space of carrier networks; it is not public either.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// checkURL reports why an address cannot receive webhooks, or nil. Only https to a public server is allowed. The delivery
// checks the address again when it connects, which also catches a name that resolves to a private address.
func checkURL(address string) error {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	if err != nil || len(address) > 500 || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return errBadURL
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return errPrivateURL
	}
	if ip := net.ParseIP(host); ip != nil && isPrivate(ip) {
		return errPrivateURL
	}
	return nil
}

// isPrivate reports whether an address belongs to this machine or to a private network.
func isPrivate(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if addr, ok := netip.AddrFromSlice(ip); ok {
		return cgnat.Contains(addr.Unmap())
	}
	return false
}

// parseEvents keeps the known events the form sent, in the order of Events. At least one is required.
func parseEvents(sent []string) ([]string, error) {
	var out []string
	for _, ev := range Events {
		if slices.Contains(sent, ev) {
			out = append(out, ev)
		}
	}
	if len(out) == 0 {
		return nil, errNoEvents
	}
	return out, nil
}

// newSecret makes the signing secret of a new address. It is shown to the owner once and stored sealed.
func newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(b), nil
}

// randomID makes a delivery id.
func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Endpoint is one address that receives events. The secret is never part of it.
type Endpoint struct {
	ID        int64
	URL       string
	Events    []string
	Active    bool
	CreatedAt string
}

// endpoints lists the addresses, newest first.
func (s *Service) endpoints(ctx context.Context) ([]Endpoint, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, url, events, active, created_at FROM webhooks_endpoints ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Endpoint
	for rows.Next() {
		e, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// endpoint loads one address; sql.ErrNoRows when it does not exist.
func (s *Service) endpoint(ctx context.Context, id int64) (Endpoint, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, url, events, active, created_at FROM webhooks_endpoints WHERE id = ?`, id)
	return scanEndpoint(row)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEndpoint(row scanner) (Endpoint, error) {
	var e Endpoint
	var events string
	var active int
	if err := row.Scan(&e.ID, &e.URL, &events, &active, &e.CreatedAt); err != nil {
		return Endpoint{}, err
	}
	e.Events = strings.Split(events, ",")
	e.Active = active == 1
	return e, nil
}

// addEndpoint stores a new address with its secret sealed.
func (s *Service) addEndpoint(ctx context.Context, address string, events []string, secret string) (int64, error) {
	sealed, err := seal(s.Key, secret)
	if err != nil {
		return 0, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO webhooks_endpoints (url, events, secret) VALUES (?, ?, ?)`,
		address, strings.Join(events, ","), sealed)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// toggleEndpoint switches an address on or off. Queued deliveries of an address that is off wait until it is on again.
func (s *Service) toggleEndpoint(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE webhooks_endpoints SET active = 1 - active WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// removeEndpoint deletes an address and the deliveries it had.
func (s *Service) removeEndpoint(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhooks_deliveries WHERE endpoint_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM webhooks_endpoints WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// recentDeliveries lists the last deliveries of an address, newest first.
func (s *Service) recentDeliveries(ctx context.Context, endpointID int64, limit int) ([]delivery, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT delivery_id, event, status, attempts, last_code, last_error, created_at
		FROM webhooks_deliveries WHERE endpoint_id = ? ORDER BY id DESC LIMIT ?`, endpointID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []delivery
	for rows.Next() {
		var d delivery
		if err := rows.Scan(&d.DeliveryID, &d.Event, &d.Status, &d.Attempts, &d.Code, &d.Error, &d.At); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// delivery is one row of an address's history.
type delivery struct {
	DeliveryID, Event, Status, Error, At string
	Attempts, Code                       int
}
