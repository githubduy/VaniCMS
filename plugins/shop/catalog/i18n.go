package catalog

import (
	"embed"
	"fmt"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed locales/*.json
var localeFS embed.FS

// Strings are the shop's translations. Their keys start with "shop.".
var Strings = loadStrings()

func loadStrings() sdk.Catalog {
	c, err := sdk.LoadCatalog(localeFS, "locales")
	if err != nil {
		panic(err)
	}
	return c
}

// T translates a shop key into lang.
func T(lang, key string) string { return Strings.T(lang, key) }

// TN translates a counted sentence with a %d into lang. The key's ".one" form is used for exactly one, and the
// ".other" form for every other number (zero and plurals), so "1 product" and "2 products" come from one key.
func TN(lang, key string, n int) string {
	form := ".other"
	if n == 1 {
		form = ".one"
	}
	return fmt.Sprintf(T(lang, key+form), n)
}
