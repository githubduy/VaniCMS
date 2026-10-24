# Plugins

A plugin is a separate program. The core starts it, talks to it over a local socket, and sends the visitor's requests to it. A plugin that crashes does not take the site down: the core restarts it, and a plugin that keeps crashing is switched off with a warning.

The Web Shop is a plugin too (`plugins/shop`), which is the best example to read.

## Layout

```
plugins/
  shop/
    vani-shop.exe      the program (vani-<id> on Linux and macOS, without .exe)
```

The core starts every `plugins/<id>/vani-<id>` it finds. Plugins are compiled Go programs that import only `github.com/vanicms/vanicms/sdk`. They cannot import the core's internals.

## A minimal plugin

```go
package main

import (
	"log"
	"net/http"

	"github.com/vanicms/vanicms/sdk"
)

func main() {
	p := sdk.New(sdk.Manifest{ID: "hello", Version: "1.0.0", Name: "Hello"})

	p.Migration("001_hello.sql", `CREATE TABLE IF NOT EXISTS hello_visits (id INTEGER PRIMARY KEY, at TEXT)`)
	p.Nav("hello.nav", "/hello")
	p.Translations(sdk.Catalog{
		"en": {"hello.nav": "Hello"},
		"vi": {"hello.nav": "Chào"},
	})

	p.Handle("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		sdk.WritePage(w, sdk.Page{Title: "Hello", Body: "<h1>Hello</h1>", Description: "A hello page"})
	})

	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
```

Build it as `plugins/hello/vani-hello.exe` (Windows) or `plugins/hello/vani-hello` (Linux, macOS). Run `vani-hello --manifest` to print its manifest.

## What a plugin can do

| Call | Purpose |
|---|---|
| `sdk.New(manifest)` | describe the plugin: id, name, version, site variant |
| `p.Handle(pattern, handler)` | a public or admin route (Go 1.22 patterns, e.g. `GET /shop/{slug}`) |
| `p.Migration(name, sql)` | SQL run once by the core. Name tables with your id as a prefix: `hello_…` |
| `p.Nav(key, path)` | a link in the site menu; the key is translated |
| `p.AdminLink(name, path)` | a link on the owner's dashboard |
| `p.Home(path)` | the page shown on `/` when this plugin's site variant is chosen |
| `p.Index(fn)` | URLs for `sitemap.xml`, `llms.txt` and `feed.json` |
| `p.Checks(fn)` | readiness items on the dashboard; the store cannot be published while one fails |
| `p.Translations(catalog)` | texts in each language (see below) |
| `p.OnHook(name, fn)` | receive a core event. Declared in the protocol; the core does not emit events yet |
| `sdk.OpenDB()` | the site database, shared with the core |
| `sdk.User(r)` | the logged-in user id and role, set by the core (0 for visitors) |
| `sdk.Locale(r)` | the visitor's language |
| `sdk.IsHTTPS(r)` | use it to set the `Secure` flag on cookies |
| `sdk.WritePage(w, page)` | return a page for the core to wrap in the theme (title, description, body, Markdown, JSON-LD) |

## Pages

Return an `sdk.Page`, not a full HTML document. The core adds the theme, the navigation, the `<title>`, meta and Open Graph tags, the canonical link, and the Markdown version (`/path.md`). Put a `Markdown` field on pages that should be readable by AI assistants. Set `NoIndex: true` on pages that must not be indexed (carts, checkout, orders).

Titles and labels may be translation keys: the core translates them when the key exists in the merged catalog.

## Translations

Keep your keys under your own name (`hello.nav`, `hello.button`). Pass one catalog per language to `p.Translations`. The core merges it into its own catalog, so navigation and readiness labels translate on the core's pages. For your own pages, use `catalog.T(sdk.Locale(r), key)` with the same data.

## Forms

- Forms that post to a plugin must be `application/x-www-form-urlencoded`. The core checks the CSRF token and then passes the body on, so the plugin reads the form as usual.
- Multipart uploads are handled by the core (media). A plugin that needs uploads should ask for an upload route in the core rather than parse multipart itself.
- Every HTML form the plugin writes gets a hidden CSRF field from the core automatically. You do not need to add one.

## Rules

- Write only your own tables (prefix). Read core tables through the SDK helpers where they exist. Append to `audit_log` for owner actions.
- Never log or return the server secret, and never put visitor data in URLs.
- Respond within a few seconds; the core gives page requests 30 seconds and checks 3 seconds.
- Keep the plugin's HTML free of inline scripts; the Content Security Policy blocks them.

## Testing

Write Gherkin features next to the plugin and run them against the real binary, the way `core/tests` does for the core. The Web Shop's unit tests and `core/tests/features/shop.feature` are good references.
