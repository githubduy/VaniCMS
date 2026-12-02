#!/usr/bin/env bash
# Vulnerability and secret scan for the VaniCMS workspace.
# 1. govulncheck v1.1.4 in every module (reachable vulnerabilities; exit code 3 = found).
#    The repo root has no go.mod (go.work only), so govulncheck runs per module directory.
# 2. gitleaks over the whole git history, if gitleaks is installed (skipped otherwise).
# Usage: scripts/security-scan.sh   (run from anywhere; it cds to the repo root)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

export GOTOOLCHAIN=local
export GOFLAGS=-buildvcs=false

modules=(core sdk plugins/shop plugins/payments plugins/support)

echo "== govulncheck v1.1.4"
status=0
for m in "${modules[@]}"; do
  echo "-- $m"
  (cd "$m" && go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...) || status=$?
done

echo "== gitleaks"
if command -v gitleaks >/dev/null 2>&1; then
  gitleaks git --redact || status=$?
else
  echo "gitleaks not found in PATH: secret scan skipped"
fi

echo "== security scan finished (exit $status)"
exit "$status"
