package tests

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/cucumber/godog"
)

// ownerSwitchesPlugin turns a plugin on or off from the Module Manager. The switch takes effect at the next start.
func (w *world) ownerSwitchesPlugin(id, state string) error {
	on := "0"
	if state == "on" {
		on = "1"
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/plugins/%s/enabled", id), url.Values{"enabled": {on}}); err != nil {
		return err
	}
	if loc := w.last.Header.Get("Location"); w.last.StatusCode != http.StatusSeeOther || loc != "/admin/plugins?saved=1" {
		return fmt.Errorf("got %d to %q, want the saved list (body %q)", w.last.StatusCode, loc, w.body)
	}
	return nil
}

// shopStillHasProducts checks that the shop's data is still in the database.
func (w *world) shopStillHasProducts() error {
	var n int
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM shop_products`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("the shop has no products in the database")
	}
	return nil
}

func registerModules(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner turns the plugin "([^"]*)" (on|off)$`, w.ownerSwitchesPlugin)
	sc.Step(`^the shop still has its products in the database$`, w.shopStillHasProducts)
}
