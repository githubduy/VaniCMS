// Package hooks is the event system of the core. A plugin emits an event through the SDK, and the core fires it here.
// Every handler registered for the event name runs in its own goroutine, so the handlers must not depend on their order.
package hooks

import (
	"context"
	"log"
	"sync"
)

// Handler runs when its event fires. It gets the event data. A panic in a handler is logged, not passed on.
type Handler func(ctx context.Context, data map[string]any)

// Bus holds the handlers of each event name.
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
}

// New returns a bus without handlers.
func New() *Bus { return &Bus{handlers: map[string][]Handler{}} }

// On registers a handler for an event name.
func (b *Bus) On(name string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[name] = append(b.handlers[name], h)
}

// Fire starts the handlers of an event and returns at once.
func (b *Bus) Fire(ctx context.Context, name string, data map[string]any) {
	b.mu.RLock()
	list := append([]Handler(nil), b.handlers[name]...)
	b.mu.RUnlock()
	for _, h := range list {
		go func(h Handler) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("hooks: %s: %v", name, r)
				}
			}()
			h(ctx, data)
		}(h)
	}
}
