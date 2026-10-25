package tests

import (
	"fmt"

	"strings"

	"github.com/cucumber/godog"
)

func (w *world) publishStore() error {
	if err := w.storefrontIsComingSoon(); err != nil { // the coming soon parts are checked before the store opens
		return err
	}
	if err := w.do(w.client, "POST", "/admin/publish", nil); err != nil {
		return err
	}
	return w.redirectedTo("/admin?published=1")
}

func (w *world) ownerTriesToPublish() error {
	return w.do(w.client, "POST", "/admin/publish", nil)
}

// visitorSees fetches a page as someone who is not logged in.
func (w *world) visitorSees(p string, code int, want string) error {
	if err := w.do(newClient(), "GET", p, nil); err != nil {
		return err
	}
	if err := w.status(code); err != nil {
		return err
	}
	if !strings.Contains(w.body, want) {
		return fmt.Errorf("body does not contain %q:\n%s", want, w.body)
	}
	return nil
}

// robotsBlocksAll checks for the exact line "Disallow: /", which blocks the whole site.
func (w *world) robotsBlocksAll(want bool) error {
	if err := w.do(w.client, "GET", "/robots.txt", nil); err != nil {
		return err
	}
	got := strings.Contains("\n"+w.body, "\nDisallow: /\n")
	if got != want {
		return fmt.Errorf("robots blocks everything = %v, want %v:\n%s", got, want, w.body)
	}
	return nil
}

func registerPublish(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the store is published$`, w.publishStore)
	sc.Step(`^the owner publishes the store$`, w.publishStore)
	sc.Step(`^the owner tries to publish the store$`, w.ownerTriesToPublish)
	sc.Step(`^a visitor sees "([^"]*)" with status (\d+) containing "([^"]*)"$`, w.visitorSees)
	sc.Step(`^the robots file blocks the whole site$`, func() error { return w.robotsBlocksAll(true) })
	sc.Step(`^the robots file lets search engines in$`, func() error { return w.robotsBlocksAll(false) })
}
