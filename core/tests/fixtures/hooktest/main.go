// Command hooktest is a sample plugin for the godog tests of the hook system. It changes the title of pages, is slow
// on the description of pages, refuses the first delivery of page.saved, and reports at /hooktest/state how many
// pages it has received.
package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

var (
	mu       sync.Mutex
	refused  int // deliveries of page.saved that were answered with an error
	received int // deliveries of page.saved that were accepted
)

func main() {
	p := sdk.New(sdk.Manifest{ID: "hooktest", Name: "Hook test", Version: "1.0.0"})
	p.OnHook("page.title", func(payload json.RawMessage) (any, error) {
		return "[F] " + text(payload), nil
	})
	p.OnHook("page.description", func(payload json.RawMessage) (any, error) {
		time.Sleep(2 * time.Second) // slower than the 200 ms a filter may take
		return text(payload), nil
	})
	p.OnHook("page.saved", func(payload json.RawMessage) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		if refused == 0 {
			refused++
			return nil, errors.New("not ready yet")
		}
		received++
		return map[string]any{"ok": true}, nil
	})
	p.Handle("GET /hooktest/event-once", func(w http.ResponseWriter, r *http.Request) {
		// Two sends with the same key: the core must handle the event once.
		for i := 0; i < 2; i++ {
			if err := sdk.EmitOnce("order-42", "hooktest.ping", map[string]any{"again": i}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		_, _ = w.Write([]byte("sent"))
	})
	p.Handle("GET /hooktest/state", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"refused": refused, "received": received})
	})
	p.Handle("GET /hooktest/event", func(w http.ResponseWriter, r *http.Request) {
		// The first tries reach a socket that is not there yet; the real one is back before the last try.
		real := os.Getenv(sdk.EnvCallback)
		_ = os.Setenv(sdk.EnvCallback, real+".missing")
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = os.Setenv(sdk.EnvCallback, real)
		}()
		if err := sdk.Emit("hooktest.ping", map[string]any{"at": time.Now().UnixNano()}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("sent"))
	})
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

// text reads a JSON string; anything else is empty.
func text(payload json.RawMessage) string {
	var s string
	_ = json.Unmarshal(payload, &s)
	return s
}
