package catalog

import (
	"strings"
	"testing"
)

// TestTN checks the plural forms: ".one" for exactly one, ".other" for the rest, in English and Vietnamese.
func TestTN(t *testing.T) {
	cases := []struct {
		lang, key string
		n         int
		want      string
	}{
		{"en", "shop.count.products", 1, "1 product"},
		{"en", "shop.count.products", 2, "2 products"},
		{"en", "shop.count.products", 0, "0 products"},
		{"en", "shop.count.collections", 1, "1 collection"},
		{"en", "shop.count.collections", 3, "3 collections"},
		{"vi", "shop.count.products", 1, "1 sản phẩm"},
		{"vi", "shop.count.products", 2, "2 sản phẩm"},
		{"fr", "shop.count.products", 2, "2 products"}, // no French: English is used
	}
	for _, c := range cases {
		if got := TN(c.lang, c.key, c.n); got != c.want {
			t.Errorf("TN(%q, %q, %d) = %q, want %q", c.lang, c.key, c.n, got, c.want)
		}
	}
}

// TestCountedKeysInBothLocales checks that every ".one" and ".other" key exists in English and Vietnamese, and that
// every plural pair has the %d the count needs.
func TestCountedKeysInBothLocales(t *testing.T) {
	for _, lang := range []string{"en", "vi"} {
		for key := range Strings[lang] {
			if !strings.HasSuffix(key, ".one") {
				continue
			}
			base := strings.TrimSuffix(key, ".one")
			for _, form := range []string{".one", ".other"} {
				s, ok := Strings[lang][base+form]
				if !ok {
					t.Errorf("%s lacks %s%s", lang, base, form)
					continue
				}
				if !strings.Contains(s, "%d") {
					t.Errorf("%s%s = %q has no %%d", base, form, s)
				}
			}
		}
	}
	for _, key := range []string{"shop.count.products", "shop.count.collections", "shop.feed.all"} {
		for _, lang := range []string{"en", "vi"} {
			if _, ok := Strings[lang][key+".one"]; !ok {
				t.Errorf("%s lacks %s.one", lang, key)
			}
		}
	}
}
