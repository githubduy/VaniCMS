#!/usr/bin/env bash
# Release build: lint and test first, then one folder and one zip per target in dist/.
#   ./build.sh 1.0.0                          all targets below
#   TARGETS="linux/amd64" ./build.sh 1.0.0    only the given targets
#   ./build.sh                                version read from VERSION file at repo root
# Any failing step stops the build.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
VERSION="${1:-$(tr -d '[:space:]' < "$ROOT/VERSION" 2>/dev/null || true)}"
VERSION="${VERSION:-dev}"
TARGETS="${TARGETS:-windows/amd64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64}"
export GOTOOLCHAIN=local CGO_ENABLED=0
GOBIN_DIR="$(go env GOPATH)"; command -v cygpath >/dev/null 2>&1 && GOBIN_DIR="$(cygpath -u "$GOBIN_DIR")"
PATH="$PATH:$GOBIN_DIR/bin"  # where `go install` puts staticcheck

unformatted="$(gofmt -l core sdk plugins)"
if [ -n "$unformatted" ]; then echo "gofmt needed:"; echo "$unformatted"; exit 1; fi
go vet ./core/... ./sdk/... ./plugins/shop/... ./plugins/payments/... ./plugins/support/...
if command -v staticcheck >/dev/null 2>&1; then
  staticcheck ./core/... ./sdk/... ./plugins/shop/... ./plugins/payments/... ./plugins/support/...
else
  echo "note: staticcheck not on PATH, skipped (CI runs it)"
fi
go test -count=1 ./core/... ./sdk/... ./plugins/shop/... ./plugins/payments/... ./plugins/support/...

PY="$(command -v python3 || command -v python)"
rm -rf dist && mkdir -p dist
for t in $TARGETS; do
  goos="${t%/*}"
  goarch="${t#*/}"
  ext=""
  [ "$goos" = windows ] && ext=".exe"
  name="vanicms-$VERSION-$goos-$goarch"
  stage="dist/$name"
  mkdir -p "$stage/plugins/shop" "$stage/plugins/payments" "$stage/plugins/support"
  GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$stage/vanicms$ext" ./core/cmd/vanicms
  GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$stage/plugins/shop/vani-shop$ext" ./plugins/shop/cmd/vani-shop
  GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$stage/plugins/payments/vani-payments$ext" ./plugins/payments/cmd/vani-payments
  GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$stage/plugins/support/vani-support$ext" ./plugins/support/cmd/vani-support
  "$PY" - "$stage" "$name" <<'PYZIP'
import os, sys, zipfile
src, name = sys.argv[1], sys.argv[2]
out = os.path.join(os.path.dirname(src), name + ".zip")
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for root, _, files in os.walk(src):
        for f in files:
            p = os.path.join(root, f)
            z.write(p, os.path.join(name, os.path.relpath(p, src)))
PYZIP
  echo "built $name"
done
ls -l dist
