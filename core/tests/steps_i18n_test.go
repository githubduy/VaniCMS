package tests

import (
	"fmt"
	"net/http"
	"strings"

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

// languageLinksBack checks that the language links on the page send the visitor back to path.
func (w *world) languageLinksBack(path string) error {
	// Inside a query value the template escapes the slash, so accept both forms.
	if !strings.Contains(w.body, "back="+path+`"`) && !strings.Contains(w.body, "back="+strings.ReplaceAll(path, "/", "%2f")+`"`) {
		return fmt.Errorf("language links do not return to %s", path)
	}
	return nil
}

func registerI18n(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the visitor switches the language to "([^"]*)" from "([^"]*)"$`, w.switchLanguage)
	sc.Step(`^the owner sets the site language to "([^"]*)"$`, w.ownerSetsLocale)
	sc.Step(`^the page links the language switch back to "([^"]*)"$`, w.languageLinksBack)
}
