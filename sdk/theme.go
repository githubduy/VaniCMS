// Theme copies of plugin templates. A theme in the data folder replaces a template by keeping its own copy in
// plugins/<plugin>/<name>; the core passes the theme's folder with each request.
package sdk

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

var (
	pluginIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	templateRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.html$`)
)

// ThemeFile returns the copy of a plugin template that the active theme keeps in plugins/<plugin>/<name>. It returns
// false when the theme has no copy, when the site uses a built-in theme, or when the names are not plain.
func ThemeFile(r *http.Request, plugin, name string) ([]byte, bool) {
	dir, err := base64.RawURLEncoding.DecodeString(r.Header.Get(HeaderThemeDir))
	if err != nil || len(dir) == 0 || !pluginIDRe.MatchString(plugin) || !templateRe.MatchString(name) {
		return nil, false
	}
	if !filepath.IsAbs(string(dir)) {
		return nil, false
	}
	// dir is set by the core (never by a visitor); plugin and name are checked above.
	b, err := os.ReadFile(filepath.Join(filepath.Clean(string(dir)), "plugins", plugin, name)) // #nosec G304 G703
	return b, err == nil
}
