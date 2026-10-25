package tests

import (
	"encoding/json"
	"fmt"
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

func registerHooks(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a visitor opens "([^"]*)" within (\d+) milliseconds$`, w.visitorOpensWithin)
	sc.Step(`^within (\d+) seconds the hook plugin has received (\d+) saved pages$`, w.hookPluginReceived)
}
