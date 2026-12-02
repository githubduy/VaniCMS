#!/usr/bin/env bash
# Vulnerability and secret scan for the VaniCMS workspace.
# 1. govulncheck v1.1.4 in every module (reachable vulnerabilities; exit code 3 = found).
#    The repo root has no go.mod (go.work only), so govulncheck runs per module directory.
# 2. gitleaks over the whole git history and the working tree (config: .gitleaks.toml).
#    Not installed: skipped locally, a failure when CI is set.
# Usage: scripts/security-scan.sh   (run from anywhere; it cds to the repo root)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

export GOTOOLCHAIN=local
export GOFLAGS=-buildvcs=false

gitleaks_version=v8.30.1   # one place to bump; keep in sync with .github/workflows/ci.yml
gitleaks_module=github.com/zricethezav/gitleaks/v8

modules=(core sdk plugins/shop plugins/payments plugins/support)

echo "== govulncheck v1.1.4"
status=0
for m in "${modules[@]}"; do
  echo "-- $m"
  (cd "$m" && go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...) || status=$?
done

echo "== gitleaks $gitleaks_version"
if command -v gitleaks >/dev/null 2>&1; then
  gl_cfg=()
  if [ -f .gitleaks.toml ]; then gl_cfg=(--config .gitleaks.toml); fi
  gitleaks git --redact "${gl_cfg[@]}" || status=$?
  gitleaks dir --redact "${gl_cfg[@]}" || status=$?
elif [ -n "${CI:-}" ]; then
  echo "gitleaks not installed (CI is set): go install $gitleaks_module@$gitleaks_version"
  status=1
else
  echo "gitleaks not found in PATH: secret scan skipped"
  echo "install: go install $gitleaks_module@$gitleaks_version"
fi

echo "== security scan finished (exit $status)"
exit "$status"
