package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
)

// startWithSamplePlugins starts VaniCMS with the hook plugin and the companion plugin, which needs it.
func (w *world) startWithSamplePlugins() error {
	w.plugins = fixtureDir
	return w.startWith(fixtureDir)
}

// startWithCompanionOnly starts VaniCMS with the companion plugin alone, so the plugin it needs is missing.
func (w *world) startWithCompanionOnly() error {
	w.plugins = aloneDir
	return w.startWith(aloneDir)
}

// ownerSwitchesOff turns a plugin off in the Module Manager; the change takes effect at the next start.
func (w *world) ownerSwitchesOff(id string) error {
	if err := w.post(w.client, "/admin/plugins/"+id+"/enabled", url.Values{"enabled": {"0"}}); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

// moduleManagerRow returns the list item of a plugin on the Module Manager page.
func (w *world) moduleManagerRow(id string) (string, error) {
	at := strings.Index(w.body, `class="plugin-id">`+id+`</code>`)
	if at < 0 {
		return "", fmt.Errorf("the Module Manager has no row for %q", id)
	}
	start := strings.LastIndex(w.body[:at], "<li>")
	end := strings.Index(w.body[at:], "</li>")
	if start < 0 || end < 0 {
		return "", fmt.Errorf("the row of %q is not closed", id)
	}
	return w.body[start : at+end], nil
}

// moduleManagerWaits checks that the row of a plugin says it waits, and names the plugin it needs.
func (w *world) moduleManagerWaits(id, need string) error {
	row, err := w.moduleManagerRow(id)
	if err != nil {
		return err
	}
	if !strings.Contains(row, "Waiting") || !strings.Contains(row, need) {
		return fmt.Errorf("the row of %q does not say it waits for %q: %s", id, need, row)
	}
	return nil
}

// moduleManagerListsHook checks that the row of a plugin lists a hook it listens to.
func (w *world) moduleManagerListsHook(hook, id string) error {
	row, err := w.moduleManagerRow(id)
	if err != nil {
		return err
	}
	if !strings.Contains(row, hook) {
		return fmt.Errorf("the row of %q does not list the hook %q: %s", id, hook, row)
	}
	return nil
}

// marketThemeReplacesCard keeps a copy of the companion card in the folder of the market theme in the data folder.
func (w *world) marketThemeReplacesCard() error {
	dir := filepath.Join(w.dir, "themes", "market", "plugins", "companion")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "card.html"), []byte(`<p class="themed">Themed card</p>`), 0o644)
}

// marketThemeReplacesShopList keeps a copy of the shop's product list in the folder of the market theme.
func (w *world) marketThemeReplacesShopList() error {
	dir := filepath.Join(w.dir, "themes", "market", "plugins", "shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "shop-list.html"), []byte(`<p class="themed">Themed shop</p>`), 0o644)
}

func registerPlugins(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^VaniCMS starts with the sample plugins$`, w.startWithSamplePlugins)
	sc.Step(`^VaniCMS starts with the companion plugin only$`, w.startWithCompanionOnly)
	sc.Step(`^the market theme replaces the card of the companion plugin$`, w.marketThemeReplacesCard)
	sc.Step(`^the market theme replaces the shop list page$`, w.marketThemeReplacesShopList)
	sc.Step(`^the owner switches off the plugin "([^"]*)" in the Module Manager$`, w.ownerSwitchesOff)
	sc.Step(`^the Module Manager shows that "([^"]*)" waits for "([^"]*)"$`, w.moduleManagerWaits)
	sc.Step(`^the Module Manager lists the hook "([^"]*)" for "([^"]*)"$`, w.moduleManagerListsHook)
}
