package tests

import (
	"net/http"
	"net/url"

	"github.com/cucumber/godog"
)

// setupPageOffers checks that the first-run page starts the account field with the given name.
func (w *world) setupPageOffers(account string) error {
	return w.getWith(w.client, "/setup", http.StatusOK, `name="account" required pattern="[A-Za-z0-9][A-Za-z0-9._-]{2,31}" autocomplete="username" value="`+account+`"`)
}

// firstAdminWithOnlyAccount creates the first admin with just an account name and a password, as the wizard lets it.
func (w *world) firstAdminWithOnlyAccount(account, pw string) error {
	if err := w.post(w.client, "/setup/admin", url.Values{"account": {account}, "password": {pw}}); err != nil {
		return err
	}
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	// The wizard sends every request back to setup until the site type and the theme are chosen.
	if err := w.chooseVariant("webshop"); err != nil {
		return err
	}
	if err := w.chooseTheme("market"); err != nil {
		return err
	}
	return w.redirectedTo("/admin")
}

func registerSetupAccount(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the setup page starts the account field with "([^"]*)"$`, w.setupPageOffers)
	sc.Step(`^the first admin is created with only the account "([^"]*)" and the password "([^"]*)"$`, w.firstAdminWithOnlyAccount)
}
