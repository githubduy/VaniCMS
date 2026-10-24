// Package catalog is the Web Shop plugin: categories, products, variants (admin + public pages).
// Files: text.go (slug, price), variants.go (option combinations), store.go (SQL), admin.go, public.go, migrations.go.
package catalog

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/vanicms/vanicms/sdk"
)

var fold = map[rune]string{}

func init() {
	groups := map[string]string{
		"a": "àáạảãâầấậẩẫăằắặẳẵäåā", "e": "èéẹẻẽêềếệểễëē", "i": "ìíịỉĩïî", "o": "òóọỏõôồốộổỗơờớợởỡöøō",
		"u": "ùúụủũưừứựửữüûū", "y": "ỳýỵỷỹÿ", "d": "đ", "c": "ç", "n": "ñ", "ss": "ß",
	}
	for to, from := range groups {
		for _, r := range from {
			fold[r] = to
		}
	}
}

// Slugify turns any title (including Vietnamese) into a-z0-9 words joined by "-".
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if f, ok := fold[r]; ok {
			b.WriteString(f)
			dash = false
			continue
		}
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "item"
	}
	return out
}

// Currency describes how amounts are stored (integer minor units) and shown.
type Currency struct {
	Code     string
	Decimals int
	Symbol   string
	After    bool   // symbol after the number (VND: 199,000 ₫)
	Num      string // number style of the request's language, a key of sdk.NumberStyles; empty means comma-dot
}

// Currencies known in v1; others fall back to 2 decimals and the ISO code.
var Currencies = map[string]Currency{
	"VND": {Code: "VND", After: true, Symbol: "₫"}, "USD": {Code: "USD", Decimals: 2, Symbol: "$"}, "EUR": {Code: "EUR", Decimals: 2, Symbol: "€"},
	"JPY": {Code: "JPY", Symbol: "¥"}, "GBP": {Code: "GBP", Decimals: 2, Symbol: "£"},
}

// CurrencyOf returns the currency for an ISO code.
func CurrencyOf(code string) Currency {
	if c, ok := Currencies[code]; ok {
		return c
	}
	return Currency{Code: code, Decimals: 2, Symbol: code + " "}
}

// ParseAmount reads "199000", "199,000" or "12.50" into minor units. ok=false for invalid or negative input.
func (c Currency) ParseAmount(s string) (int64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > c.Decimals {
		return 0, false
	}
	frac += strings.Repeat("0", c.Decimals-len(frac))
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// Format shows minor units with the symbol and the separators of the number style (comma-dot unless In sets another).
func (c Currency) Format(v int64) string {
	num := sdk.Format{NumberStyle: c.Num}.Decimal(v, c.Decimals)
	if c.After {
		return num + " " + c.Symbol
	}
	return c.Symbol + num
}

// In returns the currency written in the number style of the request's language.
func (c Currency) In(f sdk.Format) Currency {
	c.Num = f.NumberStyle
	return c
}

// Plain shows minor units as an editable number without separators or symbol ("12.50", "199000").
func (c Currency) Plain(v int64) string {
	if c.Decimals == 0 {
		return strconv.FormatInt(v, 10)
	}
	f := c
	f.Symbol, f.After, f.Num = "", false, ""
	return strings.ReplaceAll(f.Format(v), ",", "")
}
