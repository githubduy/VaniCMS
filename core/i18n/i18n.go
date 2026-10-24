// Package i18n holds the interface texts. Each language is one JSON file in locales/ (key → text).
// A missing key in the chosen language shows the English text; a missing English key shows the key itself.
package i18n

import (
	"embed"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
)

//go:embed locales/*.json
var files embed.FS

// Default is the language used when nothing else is chosen.
const Default = "en"

// CookieName stores the visitor's language choice.
const CookieName = "vani_lang"

var catalogs = map[string]map[string]string{}

func init() {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		b, err := files.ReadFile("locales/" + e.Name())
		if err != nil {
			panic(err)
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			panic(e.Name() + ": " + err.Error())
		}
		catalogs[strings.TrimSuffix(e.Name(), ".json")] = m
	}
}

// Supported lists the languages that have a catalog: Default first, then the others alphabetically.
func Supported() []string {
	var out []string
	for code := range catalogs {
		if code != Default {
			out = append(out, code)
		}
	}
	sort.Strings(out)
	return append([]string{Default}, out...)
}

// Known reports whether lang has a catalog.
func Known(lang string) bool {
	_, ok := catalogs[lang]
	return ok
}

// T returns the text for key in lang, falling back to English, then to the key.
func T(lang, key string) string {
	if s, ok := catalogs[lang][key]; ok {
		return s
	}
	if s, ok := catalogs[Default][key]; ok {
		return s
	}
	return key
}

// Merge adds a plugin's translations. Keys the core already has keep the core's text.
func Merge(c map[string]map[string]string) {
	for lang, texts := range c {
		if catalogs[lang] == nil {
			catalogs[lang] = map[string]string{}
		}
		for key, text := range texts {
			if _, ok := catalogs[lang][key]; !ok {
				catalogs[lang][key] = text
			}
		}
	}
}

// FromRequest picks the language for a request: the visitor's choice (cookie), then the site default.
func FromRequest(r *http.Request, siteDefault string) string {
	if c, err := r.Cookie(CookieName); err == nil && Known(c.Value) {
		return c.Value
	}
	if Known(siteDefault) {
		return siteDefault
	}
	return Default
}
