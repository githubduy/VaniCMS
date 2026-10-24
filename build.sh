#!/usr/bin/env bash
# Build the Windows amd64 release into dist/. Stops on the first failing step (lint before build).
set -euo pipefail
VERSION="${1:-dev}"
export GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=windows GOARCH=amd64

unformatted="$(gofmt -l core sdk plugins)"
if [ -n "$unformatted" ]; then echo "gofmt needed:"; echo "$unformatted"; exit 1; fi
go vet ./core/... ./sdk/... ./plugins/shop/...
go test ./core/... ./sdk/... ./plugins/shop/...

rm -rf dist && mkdir -p dist/plugins/shop
go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/vanicms.exe ./core/cmd/vanicms
go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/plugins/shop/vani-shop.exe ./plugins/shop/cmd/vani-shop
ls -l dist dist/plugins/shop
