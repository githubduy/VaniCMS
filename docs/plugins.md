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

## Installing a plugin

The Module Manager (`/admin/plugins`) installs a plugin from a zip. The zip holds one folder named after the plugin, and inside it the program `vani-<id>` (or `vani-<id>.exe`). The core runs the program with `--manifest` and keeps the plugin only if the id matches the folder and the protocol is the one the core speaks. The plugin starts after VaniCMS restarts, which the same page can do. See `docs/module-manager.md`. A plugin that is switched off can be removed from the same page after a restart; its data stays in the database.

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
| `p.OnHook(name, fn)` | receive a core hook: a filter returns a value, an action gets a payload (see Hooks) |
| `p.Requires(ids...)` | start this plugin only when the plugins it names run too (see Dependencies) |
| `sdk.ThemeFile(r, plugin, name)` | the active theme's copy of a plugin template, or false (see Theme copies) |
| `sdk.Emit(name, data)` | send an event to the core, whose handlers run in the background. Retried up to three times when the core cannot be reached or answers with a server error |
| `sdk.EmitOnce(key, name, data)` | like Emit, with a key you choose, such as an order id. The core handles one key once in ten minutes, so sending the same event again is safe |
| `sdk.OpenDB()` | the site database, shared with the core |
| `sdk.User(r)` | the logged-in user id and role, set by the core (0 for visitors) |
| `sdk.Locale(r)` | the visitor's language |
| `sdk.IsHTTPS(r)` | use it to set the `Secure` flag on cookies |
| `sdk.WritePage(w, page)` | return a page for the core to wrap in the theme (title, description, body, Markdown, JSON-LD) |

## Pages

Return an `sdk.Page`, not a full HTML document. The core adds the theme, the navigation, the `<title>`, meta and Open Graph tags, the canonical link, and the Markdown version (`/path.md`). Put a `Markdown` field on pages that should be readable by AI assistants. Set `NoIndex: true` on pages that must not be indexed (carts, checkout, orders).

Titles and labels may be translation keys: the core translates them when the key exists in the merged catalog.

## Hooks

The core calls a plugin for each hook the plugin subscribes to with `p.OnHook(name, fn)`.

- **Filter:** the core sends a text value and uses the value the plugin returns. A filter that takes longer than 200 ms, fails, or answers with something other than text is skipped and logged; the core keeps the value it had.
- **Action:** the core sends a payload and does not wait. Each plugin has its own queue of up to 64 actions. A failed action is tried again after 0.5 s and then 1 s; after the third failure it is logged and dropped.

The core calls these hooks today:

| Hook | Kind | Value or payload |
|---|---|---|
| `page.title` | filter | the title of a page, on the public page and the owner's preview |
| `page.description` | filter | the description of a page (its summary, or the start of its text) |
| `page.saved` | action | `{"id": …, "slug": "…", "status": "…"}` after the owner saves a page |
| `setup.variant` | action | `{"variant": "webshop", "lang": "vi"}` after the owner chooses the site type; the Web Shop makes its starter categories here |

## Dependencies

`p.Requires("shop")` tells the core to start the plugin only when each plugin it names runs too. A plugin that waits has no routes and does not run. The Module Manager shows it as waiting, with the plugins it needs. The check runs all the time. If a required plugin stops while the site runs, the plugin that needs it stops serving at once: its routes answer 503 and its hooks are not called, until the required plugin is back.

## Theme copies of templates

A theme can replace the template of a plugin page without a change to the plugin. Put the copy in the theme's folder in the data folder:

```
data/themes/<theme>/plugins/<plugin>/card.html
```

The plugin asks for it with `sdk.ThemeFile(r, "hello", "card.html")`. The function returns the copy when the active theme has one, and false otherwise, so the plugin falls back to its built-in template. The override works only when the active theme has a folder in `data/themes/<theme>/`; a theme that ships with the program has no such folder. File names must be plain: lower-case letters, digits and dashes, ending in `.html`.

The Web Shop uses the same rule for its page fragments. Its fragment `shop_list` is replaced by `plugins/shop/shop-list.html`: dashes take the place of underscores in the file name, and the file holds only the body of the fragment.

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

Write Gherkin features next to the plugin and run them against the real binary, the way `core/tests` does for the core. The Web Shop's unit tests and `core/tests/features/shop.feature` are good references. `core/tests/fixtures` holds two small sample plugins, `hooktest` and `companion`, that show hooks, dependencies and theme copies (`hooks.feature`, `plugin_dependencies.feature`).
