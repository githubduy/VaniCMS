package tests

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/cucumber/godog"
)

// gatedAddresses are storefront addresses. Until the owner publishes the store, each one answers 503 with the
// coming soon page.
var gatedAddresses = []string{"/", "/shop", "/shop/cart", "/shop/search?q=shirt"}

// openAddresses are outside the storefront: the owner's login and the password reset stay open.
var openAddresses = []string{"/login", "/password/forgot"}

// storefrontIsComingSoon scans the storefront before the store is published. Every storefront address must answer
// 503 with the coming soon page, and the login and password pages must still open. The publish step runs this scan
// first, so every feature that publishes the store checks the coming soon parts.
func (w *world) storefrontIsComingSoon() error {
	for _, p := range gatedAddresses {
		if err := w.do(newClient(), "GET", p, nil); err != nil {
			return err
		}
		if w.last.StatusCode != http.StatusServiceUnavailable || !strings.Contains(w.body, "Coming soon") {
			return fmt.Errorf("%s answered %d, want 503 with the coming soon page", p, w.last.StatusCode)
		}
	}
	for _, p := range openAddresses {
		if err := w.do(newClient(), "GET", p, nil); err != nil {
			return err
		}
		if w.last.StatusCode != http.StatusOK {
			return fmt.Errorf("%s answered %d, want 200", p, w.last.StatusCode)
		}
	}
	return nil
}

// setupShowsComingSoon counts the coming soon parts on the setup's site choice: each site type whose plugin is not
// running, and each site type that is not built yet. The count is checked in every run.
func (w *world) setupShowsComingSoon(want int) error {
	if err := w.do(w.client, "GET", "/setup", nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if got := strings.Count(w.body, "Coming soon"); got != want {
		return fmt.Errorf("the setup shows %d coming soon parts, want %d", got, want)
	}
	return nil
}

func registerComingSoon(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the setup shows (\d+) coming soon parts$`, w.setupShowsComingSoon)
	sc.Step(`^the storefront is still coming soon$`, w.storefrontIsComingSoon)
}
