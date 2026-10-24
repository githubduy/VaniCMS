package tests

import (
	"fmt"
	"net/url"
	"time"

	"github.com/cucumber/godog"
)

// startClock records the time the owner starts; the journey must finish within 4 minutes 20 seconds.
func (w *world) startClock() error {
	w.started = time.Now().UnixNano()
	return nil
}

func (w *world) configureStore(name, country string) error {
	return w.saveStore(url.Values{"name": {name}, "country": {country}, "currency": {"VND"}, "cod": {"1"}})
}

func (w *world) journeyWithin(secs int) error {
	elapsed := time.Since(time.Unix(0, w.started))
	fmt.Printf("      journey took %s (limit %ds)\n", elapsed.Round(time.Millisecond), secs)
	if elapsed > time.Duration(secs)*time.Second {
		return fmt.Errorf("journey took %s", elapsed)
	}
	return nil
}

func registerJourney(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the journey clock starts$`, w.startClock)
	sc.Step(`^the owner configures the store named "([^"]*)" in country "([^"]*)" with cash on delivery$`, w.configureStore)
	sc.Step(`^the whole journey took less than (\d+) seconds$`, w.journeyWithin)
}
