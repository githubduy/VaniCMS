package tests

import (
	"net/http"

	"github.com/cucumber/godog"
)

// switchLanguage uses the same link the language switcher on the page uses.
func (w *world) switchLanguage(code, back string) error {
	if err := w.do(w.client, "GET", "/language?to="+code+"&back="+back, nil); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

func (w *world) ownerSetsLocale(code string) error {
	if err := w.appearance(map[string]string{"locale": code}); err != nil {
		return err
	}
	return w.redirectedTo("/admin/appearance?saved=1")
}

func registerI18n(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the visitor switches the language to "([^"]*)" from "([^"]*)"$`, w.switchLanguage)
	sc.Step(`^the owner sets the site language to "([^"]*)"$`, w.ownerSetsLocale)
}
