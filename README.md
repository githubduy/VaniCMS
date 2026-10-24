# VaniCMS

Open-source CMS in Go, following the WordPress philosophy: download one file, run it, have a working web shop in 4 minutes 20 seconds.

License: GPL-3.0. Plan: [docs/plan.md](docs/plan.md).

## Status: M3 (cart, checkout, orders)

- Setup wizard, admin login with lockout, media upload (paste/drag-drop, < 900 KB), products with variants (M1–M2).
- Cart kept on the server (cookie), checkout without an account, works with JavaScript off.
- Payment: cash on delivery, bank transfer (VietQR code for Vietnamese banks, free-text IBAN/SWIFT elsewhere), or confirm by message (Zalo, WhatsApp, Messenger, Telegram link).
- Stock checked and reduced in the same transaction as the order; cancelling puts it back.
- Customer order page needs the secret link; admin order list with status filter, new-order count, status changes logged in `audit_log`.
- Store settings: name, country, currency (VND, USD, EUR, JPY, GBP), payment methods.
- Not yet: e-mail/notification on new orders (needs core hook calls), themes (M4).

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
