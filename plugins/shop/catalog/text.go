// Package catalog is the Web Shop plugin: categories, products, variants (admin + public pages).
// Files: text.go (slug, price), variants.go (option combinations), store.go (SQL), admin.go, public.go, migrations.go.
package catalog

import (
	"strconv"
	"strings"
	"unicode"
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
	After    bool // symbol after the number (VND: 199,000 ₫)
}

// Currencies known in v1; others fall back to 2 decimals and the ISO code.
var Currencies = map[string]Currency{
	"VND": {"VND", 0, "₫", true}, "USD": {"USD", 2, "$", false}, "EUR": {"EUR", 2, "€", false},
	"JPY": {"JPY", 0, "¥", false}, "GBP": {"GBP", 2, "£", false},
}

// CurrencyOf returns the currency for an ISO code.
func CurrencyOf(code string) Currency {
	if c, ok := Currencies[code]; ok {
		return c
	}
	return Currency{code, 2, code + " ", false}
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

// Format shows minor units with thousands separators and the symbol.
func (c Currency) Format(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	pow := int64(1)
	for i := 0; i < c.Decimals; i++ {
		pow *= 10
	}
	whole := strconv.FormatInt(v/pow, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	num := b.String()
	if c.Decimals > 0 {
		f := strconv.FormatInt(v%pow, 10)
		num += "." + strings.Repeat("0", c.Decimals-len(f)) + f
	}
	if neg {
		num = "-" + num
	}
	if c.After {
		return num + " " + c.Symbol
	}
	return c.Symbol + num
}

// Plain shows minor units as an editable number without separators or symbol ("12.50", "199000").
func (c Currency) Plain(v int64) string {
	if c.Decimals == 0 {
		return strconv.FormatInt(v, 10)
	}
	f := c
	f.Symbol, f.After = "", false
	return strings.ReplaceAll(f.Format(v), ",", "")
}
