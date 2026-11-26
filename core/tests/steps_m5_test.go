package tests

import (
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) responseHeader(name, want string) error {
	if got := w.last.Header.Get(name); !strings.Contains(got, want) {
		return fmt.Errorf("header %s = %q, want it to contain %q", name, got, want)
	}
	return nil
}

// rawPost posts the owner's login without any CSRF token, as a forged form from another site would.
func (w *world) rawPost(p string) error {
	res, err := newClient().PostForm(w.srv.URL+p, url.Values{"email": {"owner@example.com"}, "password": {"correct horse 42"}})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.last, w.body = res, string(b)
	return nil
}

func registerM5(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the response has header "([^"]*)" containing "([^"]*)"$`, w.responseHeader)
	sc.Step(`^a visitor posts to "([^"]*)" without a token$`, w.rawPost)
	registerBackup(sc, w)
	registerPublish(sc, w)
	registerJourney(sc, w)
	registerI18n(sc, w)
	registerPricing(sc, w)
	registerUsers(sc, w)
	registerPages(sc, w)
	registerPagesEdit(sc, w)
	registerUsersRoles(sc, w)
	registerMenu(sc, w)
	registerModules(sc, w)
	registerMail(sc, w)
	registerEvents(sc, w)
	registerSettings(sc, w)
	registerMediaLibrary(sc, w)
	registerShopBrowse(sc, w)
	registerShopSpecs(sc, w)
	registerShopSample(sc, w)
	registerSetupAccount(sc, w)
	registerShopTiers(sc, w)
	registerVisitorCart(sc, w)
	registerShopQuote(sc, w)
	registerShopExport(sc, w)
	registerShopStock(sc, w)
	registerShopVariants(sc, w)
	registerPagesManage(sc, w)
	registerComingSoon(sc, w)
}
