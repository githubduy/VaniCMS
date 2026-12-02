package catalog

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// A custom quote: one request that the staff type in, not an order from the cart. The quote is written as a .xlsx
// file in the layout of the company's quantity sheet, with the amounts as formulas.

// quoteRows is how many item rows the quote form shows.
const quoteRows = 12

// quoteLine is one priced item of a quote.
type quoteLine struct {
	Name, Unit string
	Qty, Price float64
}

// quoteInput is a validated quote request.
type quoteInput struct {
	Customer, Address, Note string
	VAT                     float64
	Lines                   []quoteLine
}

// parseNumber reads a number typed with optional thousand separators. ok is false for text that is not a number.
func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// readQuote validates the quote form. A row with no name, quantity and price is left out. Every other row needs a name,
// a quantity above zero and a price of zero or more.
func readQuote(r *http.Request) (quoteInput, []string) {
	var errs []string
	in := quoteInput{
		Customer: strings.TrimSpace(r.FormValue("customer")),
		Address:  strings.TrimSpace(r.FormValue("address")),
		Note:     strings.TrimSpace(r.FormValue("note")),
	}
	if in.Customer == "" || len([]rune(in.Customer)) > 120 {
		errs = append(errs, "shop.quote.err.customer")
	}
	vat, ok := parseNumber(r.FormValue("vat"))
	if !ok || vat < 0 || vat > 100 {
		errs = append(errs, "shop.quote.err.vat")
	}
	in.VAT = vat
	for i := range quoteRows {
		n := strconv.Itoa(i)
		name := strings.TrimSpace(r.FormValue("name_" + n))
		unit := strings.TrimSpace(r.FormValue("unit_" + n))
		qty, qok := parseNumber(r.FormValue("qty_" + n))
		price, pok := parseNumber(r.FormValue("price_" + n))
		if name == "" && r.FormValue("qty_"+n) == "" && r.FormValue("price_"+n) == "" {
			continue
		}
		if name == "" || !qok || !pok || qty <= 0 || price < 0 {
			errs = append(errs, "shop.quote.err.line")
			continue
		}
		in.Lines = append(in.Lines, quoteLine{Name: name, Unit: unit, Qty: qty, Price: price})
	}
	if len(in.Lines) == 0 && !containsKey(errs, "shop.quote.err.line") {
		errs = append(errs, "shop.quote.err.lines")
	}
	return in, errs
}

func containsKey(keys []string, k string) bool {
	for _, x := range keys {
		if x == k {
			return true
		}
	}
	return false
}

// sheetName is a worksheet name that Excel accepts: at most 31 characters, none of []:*?/\.
func sheetName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return -1
		}
		return r
	}, name)
	if rs := []rune(name); len(rs) > 31 {
		name = string(rs[:31])
	}
	if strings.TrimSpace(name) == "" {
		return "Sheet1"
	}
	return name
}

// quoteSheet lays the quote out on one sheet: the store name and the customer on top, the items with their amounts,
// the VAT and the total as formulas, and the note at the bottom. Every label is in lang; date is already formatted.
func quoteSheet(lang, store string, in quoteInput, date string) xlsxSheet {
	const cols = 6 // A to F
	label := func(key string) string { return T(lang, "shop.quote.sheet."+key) }
	merged := func(row int) string { return fmt.Sprintf("A%d:F%d", row, row) }
	sheet := xlsxSheet{Name: sheetName(label("name")), Widths: []float64{6, 42, 10, 12, 16, 18}}
	add := func(row xlsxRow) { sheet.Rows = append(sheet.Rows, row) }
	pad := func(cells ...xlsxCell) xlsxRow { // a row the width of the sheet, with blanks where the cells end
		for len(cells) < cols {
			cells = append(cells, xlsxCell{})
		}
		return cells
	}

	add(pad(xlsxText(store, styleTitle)))
	sheet.Merges = append(sheet.Merges, merged(1))
	add(pad(xlsxText(label("title"), styleTitle)))
	sheet.Merges = append(sheet.Merges, merged(2))
	add(pad(xlsxText(label("customer")+" "+in.Customer, styleBold)))
	sheet.Merges = append(sheet.Merges, merged(3))
	add(pad(xlsxText(label("address")+" "+in.Address, styleText)))
	sheet.Merges = append(sheet.Merges, merged(4))
	add(pad(xlsxText(label("date")+" "+date, styleText)))
	sheet.Merges = append(sheet.Merges, merged(5))
	add(pad())

	add(xlsxRow{xlsxText(label("no"), styleHead), xlsxText(label("item"), styleHead), xlsxText(label("unit"), styleHead),
		xlsxText(label("qty"), styleHead), xlsxText(label("price"), styleHead), xlsxText(label("amount"), styleHead)})
	first := len(sheet.Rows) + 1 // the row number of the first item, 1-based
	var subtotal float64
	for i, l := range in.Lines {
		row := first + i
		amount := l.Qty * l.Price
		subtotal += amount
		add(xlsxRow{xlsxNum(float64(i+1), styleCentre), xlsxText(l.Name, styleBox), xlsxText(l.Unit, styleBox),
			xlsxNum(l.Qty, styleBoxNumber), xlsxNum(l.Price, styleBoxMoney),
			xlsxFormula(fmt.Sprintf("D%d*E%d", row, row), amount, styleBoxMoney)})
	}
	last := first + len(in.Lines) - 1
	vat := subtotal * in.VAT / 100
	pct := strconv.FormatFloat(in.VAT, 'f', -1, 64)

	totalRow := len(sheet.Rows) + 1
	add(xlsxRow{xlsxText(label("subtotal"), styleBold), {}, {}, {}, {}, xlsxFormula(fmt.Sprintf("SUM(F%d:F%d)", first, last), subtotal, styleBoldMoney)})
	sheet.Merges = append(sheet.Merges, fmt.Sprintf("A%d:E%d", totalRow, totalRow))
	add(xlsxRow{xlsxText(fmt.Sprintf(label("vat"), pct), styleBox), {}, {}, {}, {},
		xlsxFormula(fmt.Sprintf("F%d*%s/100", totalRow, pct), vat, styleBoxMoney)})
	sheet.Merges = append(sheet.Merges, fmt.Sprintf("A%d:E%d", totalRow+1, totalRow+1))
	add(xlsxRow{xlsxText(label("total"), styleBold), {}, {}, {}, {},
		xlsxFormula(fmt.Sprintf("F%d+F%d", totalRow, totalRow+1), subtotal+vat, styleBoldMoney)})
	sheet.Merges = append(sheet.Merges, fmt.Sprintf("A%d:E%d", totalRow+2, totalRow+2))

	add(pad())
	if in.Note != "" {
		add(pad(xlsxText(label("note")+" "+in.Note, styleText)))
		sheet.Merges = append(sheet.Merges, merged(len(sheet.Rows)))
	}
	return sheet
}

// quoteFileName is the file name a quote downloads under: the translated prefix and the day in the site's time zone,
// for example quote-20261103.xlsx in English.
func quoteFileName(lang string, f sdk.Format, now time.Time) string {
	return T(lang, "shop.quote.sheet.file") + "-" + now.In(f.Location()).Format("20060102") + ".xlsx"
}

// quoteForm shows the empty quote form, or the form again with what was typed and the problems.
func (s *Shop) quoteForm(w http.ResponseWriter, r *http.Request, errs []string) {
	status := http.StatusOK
	if len(errs) > 0 {
		status = http.StatusUnprocessableEntity
	}
	render(w, r, status, "admin_quote", map[string]any{"Title": "shop.quote.title", "F": r.PostForm,
		"Rows": quoteRows, "Errors": errs, "Store": s.StoreSettings(r.Context()).Name})
}

// quoteGet shows the quote form.
func (s *Shop) quoteGet(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, "admin_quote", map[string]any{"Title": "shop.quote.title", "F": url.Values{},
		"Rows": quoteRows, "Errors": nil, "Store": s.StoreSettings(r.Context()).Name})
}

// quotePost turns the form into an .xlsx file, or shows the form again with the problems.
func (s *Shop) quotePost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	in, errs := readQuote(r)
	if len(errs) > 0 {
		s.quoteForm(w, r, errs)
		return
	}
	lang, f, now := sdk.Locale(r), sdk.FormatOf(r), time.Now()
	body, err := writeXLSX(quoteSheet(lang, s.StoreSettings(r.Context()).Name, in, f.Date(now)))
	if err != nil {
		http.Error(w, "Could not write the quote", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+quoteFileName(lang, f, now)+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}
