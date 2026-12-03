// Package webhooks is the Webhooks module: it sends the shop's events to the addresses the owner chooses, as JSON POST
// requests signed with a secret, and tries again when an address does not answer.
//
// A hook only writes the delivery to the queue and returns, so a slow or broken address never holds up checkout. A
// background worker (Work) sends the queued deliveries. Every try of a delivery carries the same X-Vani-Delivery id, so
// a receiver can drop a repeated one.
package webhooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Events are the core hooks a webhook can subscribe to.
var Events = []string{"order.created", "payment.paid", "stock.low"}

// Service is the webhooks module. DB is the site database and Key the module's key for the signing secrets; see LoadKey.
type Service struct {
	DB  *sql.DB
	Key []byte

	// Client sends the requests. Nil uses a client that refuses private and loopback addresses. Tests set it.
	Client *http.Client
	// clock gives the current time; nil uses time.Now. Tests set it.
	clock func() time.Time

	run  sync.Mutex    // one pass over the queue at a time
	wake chan struct{} // tells the worker that a delivery was queued
}

// storedLayout is how times are kept in the database: UTC, as SQLite writes them.
const storedLayout = "2006-01-02 15:04:05"

func stamp(t time.Time) string { return t.UTC().Format(storedLayout) }

// Register adds the admin pages, the migrations and the event hooks.
func (s *Service) Register(p *sdk.Plugin) {
	for name, text := range Migrations {
		p.Migration(name, text)
	}
	p.Translations(Strings)
	p.AdminLinkFor(sdk.CapManageSettings, "webhooks.admin.title", "/admin/webhooks")
	for _, ev := range Events {
		p.OnHook(ev, s.hook(ev))
	}
	s.wake = make(chan struct{}, 1)
	for _, rt := range s.routes() {
		p.Handle(rt.pattern, rt.h)
	}
}

type route struct {
	pattern string
	h       http.HandlerFunc
}

// routes lists the admin pages. Register mounts them; the tests mount the same list.
func (s *Service) routes() []route {
	manage := func(h http.HandlerFunc) http.HandlerFunc { return s.admin(sdk.CapManageSettings, h) }
	return []route{
		{"GET /admin/webhooks", manage(s.list)},
		{"POST /admin/webhooks", manage(s.create)},
		{"GET /admin/webhooks/{id}", manage(s.details)},
		{"POST /admin/webhooks/{id}/toggle", manage(s.toggle)},
		{"POST /admin/webhooks/{id}/delete", manage(s.remove)},
	}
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

// hook returns the handler for one event. It only queues the deliveries. An error makes the core try the hook again,
// which is safe because a repeated event is queued once.
func (s *Service) hook(event string) sdk.HookFunc {
	return func(payload json.RawMessage) (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := s.Enqueue(ctx, event, payload)
		if errors.Is(err, errBadPayload) {
			log.Printf("webhooks: %s not queued: %v", event, err)
			return nil, nil
		}
		return nil, err
	}
}

var errBadPayload = errors.New("webhooks: payload is not JSON")

// envelope is the body of every request.
type envelope struct {
	ID        string          `json:"id"`
	Event     string          `json:"event"`
	CreatedAt string          `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

// Enqueue queues an event for every active address that subscribed to it. An event whose key is already queued for an
// address is skipped, so a repeated event is never sent twice.
func (s *Service) Enqueue(ctx context.Context, event string, payload json.RawMessage) error {
	if !slices.Contains(Events, event) {
		return nil
	}
	if !json.Valid(payload) {
		return errBadPayload
	}
	ids, err := s.subscribers(ctx, event)
	if err != nil || len(ids) == 0 {
		return err
	}
	now := s.now()
	key := eventKey(event, payload)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		deliveryID, err := randomID()
		if err != nil {
			return err
		}
		body, err := json.Marshal(envelope{ID: deliveryID, Event: event, CreatedAt: now.UTC().Format(time.RFC3339), Data: payload})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO webhooks_deliveries
			(endpoint_id, event, event_key, delivery_id, body, next_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, event, key, deliveryID, string(body), stamp(now), stamp(now)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.signal()
	return nil
}

// subscribers lists the ids of the active addresses that take the event.
func (s *Service) subscribers(ctx context.Context, event string) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, events FROM webhooks_endpoints WHERE active = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var events string
		if err := rows.Scan(&id, &events); err != nil {
			return nil, err
		}
		if slices.Contains(strings.Split(events, ","), event) {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// eventKey is the identity of an event: the order code, the paid charge, or else the payload itself. The core sends the
// same payload again when a hook fails, so the same event always gets the same key.
func eventKey(event string, payload json.RawMessage) string {
	var p struct {
		Code        string `json:"code"`
		Owner       string `json:"owner"`
		Ref         string `json:"ref"`
		ProviderRef string `json:"provider_ref"`
	}
	_ = json.Unmarshal(payload, &p)
	switch {
	case event == "order.created" && p.Code != "":
		return "order:" + p.Code
	case event == "payment.paid" && p.Owner != "" && p.Ref != "":
		return "paid:" + p.Owner + ":" + p.Ref + ":" + p.ProviderRef
	}
	sum := sha256.Sum256(append([]byte(event+"\n"), payload...))
	return "payload:" + hex.EncodeToString(sum[:])
}

// signal wakes the worker without waiting for its next tick.
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}
