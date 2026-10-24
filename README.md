# VaniCMS

Open-source CMS in Go, following the WordPress philosophy: download one file, run it, have a working web shop in 4 minutes 20 seconds.

License: GPL-3.0. Plan: [docs/plan.md](docs/plan.md).

## Status: M1 (setup + plugin process)

- `vanicms.exe` starts the plugins in `plugins/<id>/vani-<id>.exe` as child processes (unix socket + token), proxies their routes, restarts them if they crash.
- First run opens `/setup`: admin account (pbkdf2, session cookie) → site type (Web Shop from the shop plugin; News/Business coming soon) → theme. Then `/setup` is closed.
- `/shop` is served by `vani-shop.exe` through the core. Products arrive in M2.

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
