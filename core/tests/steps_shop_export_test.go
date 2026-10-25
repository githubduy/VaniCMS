package tests

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/cucumber/godog"
)

// ownerDownloadsCSV fetches one of the owner's CSV downloads.
func (w *world) ownerDownloadsCSV(path string) error {
	if err := w.do(w.client, "GET", path, nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if ct := w.last.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		return fmt.Errorf("content type %q, want text/csv", ct)
	}
	return nil
}

// csvBody is the last response without the byte order mark that starts every CSV file.
func (w *world) csvBody() string { return strings.TrimPrefix(w.body, "\xEF\xBB\xBF") }

// csvHasHeader checks the first line of the last CSV download.
func (w *world) csvHasHeader(header string) error {
	if !strings.HasPrefix(w.csvBody(), header+"\n") {
		return fmt.Errorf("the CSV starts with %q, want %q", strings.SplitN(w.csvBody(), "\n", 2)[0], header)
	}
	return nil
}

// csvContains checks that the last CSV download holds both texts.
func (w *world) csvContains(a, b string) error {
	for _, want := range []string{a, b} {
		if !strings.Contains(w.csvBody(), want) {
			return fmt.Errorf("the CSV does not contain %q:\n%s", want, w.body)
		}
	}
	return nil
}

func registerShopExport(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner downloads the product list as CSV$`, func() error { return w.ownerDownloadsCSV("/admin/shop/products.csv") })
	sc.Step(`^the owner downloads the orders as CSV$`, func() error { return w.ownerDownloadsCSV("/admin/shop/orders.csv") })
	sc.Step(`^the CSV has the header "([^"]*)"$`, w.csvHasHeader)
	sc.Step(`^the CSV contains "([^"]*)" and "([^"]*)"$`, w.csvContains)
}
