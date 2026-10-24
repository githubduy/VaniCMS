package catalog

import (
	"embed"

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
