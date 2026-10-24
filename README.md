# VaniCMS

Open-source CMS in Go, following the WordPress philosophy: download one file, run it, have a working web shop in 4 minutes 20 seconds.

License: GPL-3.0. Plan: [docs/plan.md](docs/plan.md).

## Status: M4 (themes, SEO, AI-readable)

- M1–M3: setup wizard, login, media, products with variants, cart, checkout, orders, VietQR.
- Themes: Aurora, Market, Minimal (embedded; a folder `data/themes/<id>/` overrides any file). Each theme has `theme.css`, `mobile.css`, `desktop.css`. Admin → Appearance: theme, accent colour, font, logo, site name/description.
- Plugin public pages are sent to the core as a page envelope (`sdk.Page`: title, description, body, Markdown, JSON-LD) and wrapped in the active theme; the web-shop home page is the shop.
- SEO: one `<h1>`, `<title>`, meta description, canonical, Open Graph/Twitter, JSON-LD (WebSite, Organization, BreadcrumbList, Product+Offer), `noindex` on cart/checkout/order, `sitemap.xml`, `robots.txt`, responsive `srcset` images.
- AI-readable: `/llms.txt`, any page + `.md` returns Markdown, `/feed.json` (JSON Feed 1.1), `/products.json`; one switch blocks AI crawlers in `robots.txt`.
- Product page: 4 KB HTML, ~9 KB CSS, no JavaScript. Lighthouse not measured yet (no Chrome on the build machine).

## Layout (go.work)

```
core/            vanicms.exe — cmd/, app/httpapi, shared/{config,sqlitex,browser}, migrations/, tests/ (godog)
sdk/             the only package plugins may import
plugins/shop/    vani-shop.exe — Web Shop plugin, separate process
docs/plan.md     development plan
```

## Develop (Windows, Go 1.25)

```bash
export GOTOOLCHAIN=local
go vet ./core/... ./sdk/... ./plugins/shop/...
go test ./core/...                 # unit + Gherkin features (core/tests/features)
./build.sh 0.0.1                   # lint + test, then dist/vanicms.exe + dist/plugins/shop/vani-shop.exe
dist/vanicms.exe --no-browser --port 8080
```

Flags: `--data <dir>`, `--port <n>` (falls back to a free port), `--no-browser`.

Every feature starts as a `.feature` file under `core/tests/features/`; run a subset with `GODOG_TAGS=@core`.
