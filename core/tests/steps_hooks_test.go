package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"
)

// visitorOpensWithin opens a page as a visitor and expects the answer within the time given.
func (w *world) visitorOpensWithin(path string, ms int) error {
	start := time.Now()
	if err := w.do(newClient(), "GET", path, nil); err != nil {
		return err
	}
	if took := time.Since(start); took > time.Duration(ms)*time.Millisecond {
		return fmt.Errorf("the answer took %v, want at most %d ms", took, ms)
	}
	return nil
}

// hookPluginReceived waits until the sample plugin has accepted the number of pages asked for, and checks that
// it refused exactly one delivery first, so the action was delivered again.
func (w *world) hookPluginReceived(seconds, want int) error {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	var got map[string]int
	for {
		if err := w.do(w.client, "GET", "/hooktest/state", nil); err != nil {
			return err
		}
		got = map[string]int{}
		if err := json.Unmarshal([]byte(w.body), &got); err != nil {
			return fmt.Errorf("state %q: %w", w.body, err)
		}
		if got["received"] == want {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the plugin received %d pages, want %d (state %v)", got["received"], want, got)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got["refused"] != 1 {
		return fmt.Errorf("the plugin refused %d deliveries, want 1 (state %v)", got["refused"], got)
	}
	return nil
}

// countEvents counts the events of one name that the core handles from now on.
func (w *world) countEvents(name string) error {
	n := new(atomic.Int32)
	w.events = n
	w.app.Plugins.Bus.On(name, func(context.Context, map[string]any) { n.Add(1) })
	return nil
}

// eventsReceived waits until the counted events reach the number asked for.
func (w *world) eventsReceived(seconds, want int) error {
	if w.events == nil {
		return fmt.Errorf("no event is counted")
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for w.events.Load() != int32(want) {
		if time.Now().After(deadline) {
			return fmt.Errorf("the core handled %d events, want %d", w.events.Load(), want)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// shopHasCategory waits until the shop has a category with this name.
func (w *world) shopHasCategory(seconds int, name string) error {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for {
		var n int
		if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM shop_categories WHERE name = ?`, name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the shop has no category %q", name)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func registerHooks(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a visitor opens "([^"]*)" within (\d+) milliseconds$`, w.visitorOpensWithin)
	sc.Step(`^within (\d+) seconds the hook plugin has received (\d+) saved pages$`, w.hookPluginReceived)
	sc.Step(`^the core counts the event "([^"]*)"$`, w.countEvents)
	sc.Step(`^within (\d+) seconds the core has received (\d+) events$`, w.eventsReceived)
	sc.Step(`^within (\d+) seconds the shop has the category "([^"]*)"$`, w.shopHasCategory)
}
