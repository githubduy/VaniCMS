package sdk

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// HeaderLocale carries the visitor's language from the core to the plugin.
const HeaderLocale = "X-Vani-Locale"

// DefaultLocale is used when a request names no language.
const DefaultLocale = "en"

// Catalog holds translations: language → key → text. A plugin ships one JSON file per language and
// keeps its keys under its own name (for example "shop.nav"), so they never clash with the core's keys.
type Catalog map[string]map[string]string

// LoadCatalog reads dir/<lang>.json from fsys, for example an embed.FS.
func LoadCatalog(fsys fs.FS, dir string) (Catalog, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	c := Catalog{}
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".json" {
			continue
		}
		b, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		c[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	return c, nil
}

// T returns the text for key in lang, falling back to English, then to the key itself.
func (c Catalog) T(lang, key string) string {
	if s, ok := c[lang][key]; ok {
		return s
	}
	if s, ok := c[DefaultLocale][key]; ok {
		return s
	}
	return key
}

// Locale returns the language the core chose for this request.
func Locale(r *http.Request) string {
	if l := r.Header.Get(HeaderLocale); l != "" {
		return l
	}
	return DefaultLocale
}

type localeKey struct{}

// LocaleFrom returns the language a checks or index request was made in.
func LocaleFrom(ctx context.Context) string {
	if l, ok := ctx.Value(localeKey{}).(string); ok {
		return l
	}
	return DefaultLocale
}

// withLocale is the request context with the language of the request, for checks and index functions.
func withLocale(r *http.Request) context.Context {
	return context.WithValue(r.Context(), localeKey{}, Locale(r))
}

// Translations registers the plugin's catalog. The core merges it into its own texts, so labels that the
// plugin returns as keys (navigation, readiness checks) are translated on the core's pages.
func (p *Plugin) Translations(c Catalog) { p.manifest.Strings = c }
