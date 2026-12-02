package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the site zone of the file name, even where the system has no zone database

	"github.com/vanicms/vanicms/sdk"
)

// readSheet unzips a written quote and returns its sheet XML.
func readSheet(t *testing.T, body []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("not a zip file: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatal("no sheet in the quote")
	return ""
}

// TestWriteQuoteFile checks that the quote is a zip with the parts a spreadsheet needs, a well-formed sheet, the customer,
// and the amounts as formulas with their values.
func TestWriteQuoteFile(t *testing.T) {
	in := quoteInput{Customer: "Công ty A & B", Address: "1 Lê Lợi", VAT: 8, Note: "Bảo hành 12 tháng",
		Lines: []quoteLine{{Name: "Bàn họp", Unit: "cái", Qty: 2, Price: 1500000}, {Name: "Tủ <T-02>", Unit: "m2", Qty: 5, Price: 250000}}}
	body, err := writeXLSX(quoteSheet("vi", "F-House", in, "03/11/2026"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if !bytes.Contains(body, []byte(part)) {
			t.Errorf("part %s missing", part)
		}
	}
	sheet := readSheet(t, body)
	var v struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(sheet), &v); err != nil {
		t.Fatalf("sheet is not well-formed XML: %v", err)
	}
	for _, want := range []string{"Công ty A &amp; B", "Tủ &lt;T-02&gt;", "<f>SUM(F8:F9)</f>", "<f>D8*E8</f>", "<v>3000000</v>", "<v>340000</v>", "<f>F10*8/100</f>", "<v>4590000</v>", "Bảo hành 12 tháng"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %q", want)
		}
	}
}

// TestNumbersWritePlain checks that large and fractional numbers are written without an exponent.
func TestNumbersWritePlain(t *testing.T) {
	if got := num(1234567890123); got != "1234567890123" {
		t.Errorf("num = %q", got)
	}
	if got := num(0.5); got != "0.5" {
		t.Errorf("num(0.5) = %q", got)
	}
}

// TestReadQuote checks the form rules: a customer, a VAT from 0 to 100, at least one item, and the items' values.
func TestReadQuote(t *testing.T) {
	post := func(v url.Values) (quoteInput, []string) {
		r := httptest.NewRequest("POST", "/admin/shop/quote", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ParseForm()
		return readQuote(r)
	}
	in, errs := post(url.Values{"customer": {"A"}, "vat": {"8"}, "name_0": {"Bàn"}, "unit_0": {"cái"}, "qty_0": {"2"}, "price_0": {"1,500,000"}, "name_3": {""}})
	if len(errs) != 0 || len(in.Lines) != 1 || in.Lines[0].Price != 1500000 {
		t.Fatalf("valid quote: lines %v, errors %v", in.Lines, errs)
	}
	if _, errs := post(url.Values{"customer": {""}, "vat": {"8"}, "name_0": {"Bàn"}, "qty_0": {"1"}, "price_0": {"1"}}); !containsKey(errs, "shop.quote.err.customer") {
		t.Errorf("empty customer accepted: %v", errs)
	}
	if _, errs := post(url.Values{"customer": {"A"}, "vat": {"120"}, "name_0": {"Bàn"}, "qty_0": {"1"}, "price_0": {"1"}}); !containsKey(errs, "shop.quote.err.vat") {
		t.Errorf("VAT 120 accepted: %v", errs)
	}
	if _, errs := post(url.Values{"customer": {"A"}, "vat": {"8"}}); !containsKey(errs, "shop.quote.err.lines") {
		t.Errorf("quote without items accepted: %v", errs)
	}
	if _, errs := post(url.Values{"customer": {"A"}, "vat": {"8"}, "name_0": {"Bàn"}, "qty_0": {"0"}, "price_0": {"1"}}); !containsKey(errs, "shop.quote.err.line") {
		t.Errorf("zero quantity accepted: %v", errs)
	}
}

// TestQuoteFileName checks the day in the file name, in the site's time zone, and the name in each language.
func TestQuoteFileName(t *testing.T) {
	now := time.Date(2026, 11, 2, 18, 30, 0, 0, time.UTC) // 01:30 on 3 November in Vietnam
	vn := sdk.Format{Zone: "Asia/Ho_Chi_Minh"}
	if got := quoteFileName("vi", vn, now); got != "bao-gia-20261103.xlsx" {
		t.Errorf("vi file name = %q, want the Vietnam day", got)
	}
	if got := quoteFileName("en", vn, now); got != "quote-20261103.xlsx" {
		t.Errorf("en file name = %q", got)
	}
	if got := quoteFileName("en", sdk.Format{Zone: "UTC"}, now); got != "quote-20261102.xlsx" {
		t.Errorf("UTC file name = %q, want the UTC day", got)
	}
}

// TestQuoteSheetLanguage checks that the labels come in the language of the quote: QUOTE and Total in English, BÁO GIÁ
// in Vietnamese, and that the sheet name is valid for Excel.
func TestQuoteSheetLanguage(t *testing.T) {
	in := quoteInput{Customer: "ACME", VAT: 10, Lines: []quoteLine{{Name: "Bolt", Unit: "pc", Qty: 3, Price: 2}}}
	en := quoteSheet("en", "Store", in, "11/03/2026")
	enBody, err := writeXLSX(en)
	if err != nil {
		t.Fatal(err)
	}
	if sheet := readSheet(t, enBody); !strings.Contains(sheet, "QUOTE") || !strings.Contains(sheet, "Total") || strings.Contains(sheet, "BÁO GIÁ") {
		t.Errorf("English quote labels wrong")
	}
	vi := quoteSheet("vi", "Store", in, "03/11/2026")
	viBody, err := writeXLSX(vi)
	if err != nil {
		t.Fatal(err)
	}
	if sheet := readSheet(t, viBody); !strings.Contains(sheet, "BÁO GIÁ") || !strings.Contains(sheet, "Tổng cộng") {
		t.Errorf("Vietnamese quote labels wrong")
	}
	if en.Name != "Quote" || vi.Name != "Báo giá" {
		t.Errorf("sheet names = %q, %q", en.Name, vi.Name)
	}
}

// TestSheetName checks the Excel rules for a worksheet name: no []:*?/\ and at most 31 characters.
func TestSheetName(t *testing.T) {
	if got := sheetName("Bảng [1]: a/b?c*d\\e"); got != "Bảng 1 abcde" {
		t.Errorf("sheetName = %q", got)
	}
	long := strings.Repeat("ế", 40)
	if got := sheetName(long); len([]rune(got)) != 31 {
		t.Errorf("long name has %d characters, want 31", len([]rune(got)))
	}
	if got := sheetName(" [] "); got != "Sheet1" {
		t.Errorf("empty name = %q, want Sheet1", got)
	}
}
