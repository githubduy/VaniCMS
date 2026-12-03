package webhooks

import (
	"embed"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed locales/*.json
var localeFS embed.FS

// Strings are the module's translations. Their keys start with "webhooks.".
var Strings = loadStrings()

func loadStrings() sdk.Catalog {
	c, err := sdk.LoadCatalog(localeFS, "locales")
	if err != nil {
		panic(err)
	}
	return c
}

// T translates a webhooks key into lang.
func T(lang, key string) string { return Strings.T(lang, key) }
