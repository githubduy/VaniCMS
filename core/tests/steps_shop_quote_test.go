package tests

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

// quoteForm is a custom quote with one item, as the owner types it into the admin page.
func quoteForm(customer string) url.Values {
	return url.Values{"customer": {customer}, "vat": {"8"}, "name_0": {"Bàn họp"}, "unit_0": {"cái"},
		"qty_0": {"2"}, "price_0": {"1500000"}}
}

// ownerDownloadsQuote posts a custom quote and checks that the answer is a spreadsheet that names the customer.
func (w *world) ownerDownloadsQuote(customer string) error {
	if err := w.do(w.client, "POST", "/admin/shop/quote", quoteForm(customer)); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if ct := w.last.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml") {
		return fmt.Errorf("content type %q, want a spreadsheet", ct)
	}
	zr, err := zip.NewReader(bytes.NewReader([]byte(w.body)), int64(len(w.body)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if f.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		if !strings.Contains(string(b), customer) {
			return fmt.Errorf("the quote does not name %q", customer)
		}
		return nil
	}
	return fmt.Errorf("the quote has no sheet")
}

// ownerTriesQuoteWithoutItems checks that a quote with no item is refused with the form again.
func (w *world) ownerTriesQuoteWithoutItems(customer string) error {
	if err := w.do(w.client, "POST", "/admin/shop/quote", url.Values{"customer": {customer}, "vat": {"8"}}); err != nil {
		return err
	}
	return w.status(http.StatusUnprocessableEntity)
}

func registerShopQuote(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner downloads a custom quote for "([^"]*)"$`, w.ownerDownloadsQuote)
	sc.Step(`^the owner tries a custom quote for "([^"]*)" with no items$`, w.ownerTriesQuoteWithoutItems)
}
