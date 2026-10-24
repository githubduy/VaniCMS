package tests

import (
	"fmt"
	"time"

	"github.com/cucumber/godog"
)

// outboxHolds waits for the outbox to hold a message to the address whose subject contains the text. The owner's
// notice is sent from a goroutine, so the check waits a little.
func (w *world) outboxHolds(to, text string) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox WHERE to_addr = ? AND subject LIKE '%' || ? || '%'`, to, text).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("no outbox message to %s with %q in the subject", to, text)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func registerEvents(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the outbox holds a message to "([^"]*)" containing "([^"]*)"$`, w.outboxHolds)
}
