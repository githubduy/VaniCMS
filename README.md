# VaniCMS

An open-source CMS written in Go, built on the WordPress idea: download one program, run it, and have a working web shop in about four minutes.

- Licence: GPL-3.0
- Plan and decisions: [docs/plan.md](docs/plan.md)
- Guides: [quickstart](docs/quickstart.md) · [themes](docs/themes.md) · [plugins](docs/plugins.md) · [deploy on a VPS](docs/deploy-vps.md)

## Status

Milestones M0–M5 are done (plan.md, section 13). Not yet: the user test with five people (M6), a measured Lighthouse score, the browser version of the 4:20 journey, and the optional image helper `vani-img`.

## What it does (v0.5)

- Setup wizard: admin account, site type, theme. Restore from a backup on a fresh install.
- Admin login with lockout after five wrong passwords; every form protected with a CSRF token.
- Products with variants (size, colour), photos pasted, dropped or chosen; each photo is compressed to about 900 KB.
- Cart and checkout without an account. Payment: cash on delivery, bank transfer (VietQR for Vietnamese banks), or confirm by message (Zalo, WhatsApp, Messenger, Telegram).
- Stock checked and reduced in the same transaction as the order; cancelling restores it.
- Publish gate: visitors see "Coming soon" until the owner publishes, after a readiness checklist.
- Three themes (Aurora, Market, Minimal); your own themes in `data/themes/`.
- SEO: titles, descriptions, canonical links, Open Graph, structured data, sitemap, robots.txt. For AI assistants: `/llms.txt`, Markdown versions of pages, feeds and `/products.json`, with a switch to block AI crawlers.
- Backup download and restore (the restore is applied on the next start).
- English and Tiếng Việt.
- Security: CSRF, security headers, strict Content Security Policy, PBKDF2 passwords, HTTPS-aware cookies.

## Layout

```
core/            vanicms — program, router, features, shared packages, Gherkin features in core/tests
sdk/             the only package plugins may import
plugins/shop/    vani-shop — the Web Shop plugin (separate program)
docs/            plan and guides
build.sh         lint, test and build every target into dist/
.github/         CI: test on Windows, Linux and macOS, then a release build
go.work          the three Go modules as one workspace
```

## Build and test

```bash
export GOTOOLCHAIN=local
./build.sh 0.5.0                 # gofmt, vet, staticcheck (if installed), tests, then the zips in dist/
TARGETS="linux/amd64" ./build.sh 0.5.0   # one target only
```

Targets: `windows/amd64`, `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`. Each zip is about 10 to 11 MB and contains the program and the shop plugin.

Tests: `go test ./core/... ./sdk/... ./plugins/shop/...` runs the unit tests and the Gherkin features in `core/tests/features` (godog). Run a subset with `GODOG_TAGS=@checkout go test ./core/tests/`.

## Known limits

- Plugin hooks are declared in the protocol, but the core does not send events yet.
- No email (SMTP) and no password reset yet.
- Themes replace CSS and the page layout of the core; the templates of plugin pages cannot be replaced yet.
- Admin pages are not themed.
- Measured here: the HTTP version of the 4:20 journey (about 5 s in the test) and cold start (about 1 s warm). Not yet measured: a Lighthouse score and the browser version of the journey.
- Tested on Windows here; Linux and macOS are tested by CI.
