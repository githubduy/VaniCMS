package tests

import (
	"net/url"

	"github.com/cucumber/godog"
)

// ownerSavesGeneralSettings posts the General settings form. Fields the table leaves out keep their defaults.
func (w *world) ownerSavesGeneralSettings(t *godog.Table) error {
	form := url.Values{"timezone": {"UTC"}, "date_style.en": {"dmon"}, "number_style.en": {"comma-dot"},
		"date_style.vi": {"dmy"}, "number_style.vi": {"dot-comma"}}
	for _, row := range tableRows(t) {
		form.Set(row["field"], row["value"])
	}
	return w.do(w.client, "POST", "/admin/settings", form)
}

// everyOrderWasPlacedAt sets the time of all orders, so the pages show a moment the test knows.
func (w *world) everyOrderWasPlacedAt(stamp string) error {
	_, err := w.app.DB.Exec(`UPDATE shop_orders SET created_at = ?`, stamp)
	return err
}

func registerSettings(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner saves the general settings:$`, w.ownerSavesGeneralSettings)
	sc.Step(`^every order was placed at "([^"]*)" UTC$`, w.everyOrderWasPlacedAt)
}
