# VaniCMS

Open-source CMS in Go, following the WordPress philosophy: download one file, run it, have a working web shop in 4 minutes 20 seconds.

License: GPL-3.0. Plan: [docs/plan.md](docs/plan.md).

## Status: M2 (shop catalog + media)

- Setup wizard (M1), then `/login` with lockout after 5 wrong passwords (15 min); `/admin` dashboard lists plugin pages.
- Media: paste (Ctrl+V), drag-drop or choose photos; the browser shrinks them, the core re-processes every image (EXIF rotation, white background, ≤ 1600 px, < 900 KB, 800/400 px versions, SHA-256 de-duplication). 8 MB photo ≈ 1.5 s.
- Shop plugin (separate process, its own migrations run by the core): products with category, photos, up to 2 options → variants with their own price/stock, draft/publish; public `/shop` and `/shop/{slug}`.
- Every non-GET request from another site is refused (Origin check), including plugin forms.
- Cart and checkout: M3.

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
