# VaniCMS

VaniCMS is an open-source CMS and web shop, written in Go. The core is one program. It keeps its data in a `data/` folder next to the program, unless you give another folder with `--data`. The shop, payments and support modules run as separate programs beside the core.

- Licence: GPL-3.0 (see [LICENSE](LICENSE))
- Plan and decisions: [docs/plan.md](docs/plan.md)
- Guides: [quickstart](docs/quickstart.md) · [themes](docs/themes.md) · [plugins](docs/plugins.md) · [deploy on a VPS](docs/deploy-vps.md)

## What it does

- Setup wizard: admin account, site type, theme. On a fresh install you can restore a backup instead.
- Admin login. After five wrong passwords the account is locked for 15 minutes. Every form has a CSRF token.
- Password reset by an email link. A link works for one hour, and only once.
- Products with variants, for example sizes. Photos are compressed to a target of about 900 KB.
- Cart and checkout without an account.
- Stock is checked and reduced in the same database transaction as the order. A cancelled order puts the stock back.
- Publish gate: visitors see a "Coming soon" page until you publish the store.
- Backup download. A restore is applied at the next start.
- SEO: titles, descriptions, canonical links, Open Graph, structured data, sitemap and robots.txt. An owner switch blocks AI crawlers.
- For AI assistants: `/llms.txt`, Markdown versions of pages, feeds and `/products.json`.
- Languages: English and Tiếng Việt.
- Security: CSRF, security headers, a Content Security Policy, PBKDF2 password hashes, and cookies marked `Secure` behind HTTPS.

### Themes

Five themes are built in: Aurora, Flower & fruit, Industrial, Market and Minimal. Your own theme goes in `data/themes/<id>/`. A custom theme can also replace the templates of plugin pages.

### Payments (`vani-payments`)

- Stripe Checkout for card payments.
- PayPal.
- The owner enters the provider keys in the admin settings.

### Support (`vani-support`)

- Contact form at `/ho-tro/lien-he`.
- Web chat with the shop's staff. Staff answer in the admin inbox.
- Policy pages at `/ho-tro/chinh-sach/<slug>`, which the owner edits.

### Shop features (`vani-shop`)

- Coupons.
- Tier pricing: bulk price steps by quantity.
- Custom quotes. Staff type a quote and export it as an `.xlsx` file.
- Search by name, description or SKU.
- Collections page: one card per category.
- Payment by cash on delivery, by bank transfer (VietQR for Vietnamese banks), or by message (Zalo, WhatsApp, Messenger, Telegram).

## Layout

```
core/            vanicms: the program, router, features, shared packages, Gherkin features in core/tests
sdk/             the only package plugins may import
plugins/shop/    vani-shop: the web shop plugin (separate program)
plugins/payments/ vani-payments: Stripe Checkout and PayPal (separate program)
plugins/support/ vani-support: contact form, chat and policy pages (separate program)
docs/            plan and guides
build.sh         lint, test and build every target into dist/
VERSION          the version the build uses
.github/         CI: test on Windows, Linux and macOS, then a release build
go.work          the Go modules as one workspace
```

## Build and test

The build reads the version from the `VERSION` file at the repository root.

```bash
export GOTOOLCHAIN=local
./build.sh                               # version from VERSION
./build.sh 1.2.0                         # or give the version on the command line
TARGETS="linux/amd64" ./build.sh         # one target only
```

`build.sh` runs gofmt, vet, staticcheck (if it is installed) and the tests first. Then it deletes and recreates `dist/`. For each target it writes one folder and one zip. Each zip holds the program and the three plugins.

Targets: `windows/amd64`, `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`.

Tests:

```bash
go test -count=1 ./core/... ./sdk/... ./plugins/shop/... ./plugins/payments/... ./plugins/support/...
```

This runs the unit tests and the Gherkin features in `core/tests/features` (godog). To run a subset of the features, set tags: `GODOG_TAGS=@checkout go test ./core/tests/`.

The browser test checks page layout at 375 px and 1366 px. It needs Chromium for Playwright and skips when no browser is found:

```bash
go test -tags browser -run TestBrowser -count=1 ./core/tests/
```

## Known limits

- Stripe and PayPal keys are stored in the database as plain text, not encrypted.
- PayPal has no webhook. A PayPal payment is confirmed when the buyer returns to the shop. Stripe has a webhook.
- Card payments and PayPal have not been tested with live accounts.
- No AI writing, translation or chat-reply feature.
- Only English and Tiếng Việt.
- One install is one store. For more stores, run one install per store. See [deploy on a VPS](docs/deploy-vps.md).
- Windows and macOS zips are built, but they are not released.
- The browser test checks page layout only. There is no browser test of the shopping journey yet.
