# VaniCMS

Open-source CMS in Go, following the WordPress philosophy: download one file, run it, have a working web shop in 4 minutes 20 seconds.

License: GPL-3.0. Plan: [docs/plan.md](docs/plan.md).

## Status: M0 (skeleton)

- `vanicms.exe` starts in ~50 ms, creates `data/` (config.json, site.db, uploads/) next to itself, applies core migrations, opens the browser.
- `GET /` hello page, `GET /healthz` health check.
- `plugins/shop/vani-shop.exe --manifest` prints the plugin manifest (plugin protocol lands in M1).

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
