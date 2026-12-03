#!/usr/bin/env bash
# Vulnerability, Go security and secret scan for the VaniCMS workspace.
# 1. govulncheck v1.1.4 in every module (reachable vulnerabilities; exit code 3 = found).
#    The repo root has no go.mod (go.work only), so govulncheck runs per module directory.
# 2. gosec v2.30.0 in every module, MEDIUM and HIGH findings only. LOW (mostly unchecked errors) is not gated.
#    Exceptions are the gosec_exceptions lines below, each with its reason. Any other finding fails the scan.
# 3. gitleaks over the whole git history and the working tree (config: .gitleaks.toml).
#    Not installed: skipped locally, a failure when CI is set.
# Usage: scripts/security-scan.sh   (run from anywhere; it cds to the repo root)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

export GOTOOLCHAIN=local
export GOFLAGS=-buildvcs=false

gosec_version=v2.30.0   # one place to bump
gosec_module=github.com/securego/gosec/v2

gitleaks_version=v8.30.1   # one place to bump; keep in sync with .github/workflows/ci.yml
gitleaks_module=github.com/zricethezav/gitleaks/v8

modules=(core sdk plugins/shop plugins/payments plugins/support)

# gosec exceptions, one "path regex:rule ids" entry per line (gosec -exclude-rules; the regex is matched
# unanchored against the file path gosec reports). Keep each reason next to its line.
gosec_exceptions=(
  # Test fixture programs built by core/tests/fixtures_test.go (hooktest, badproto). Not shipped in dist/.
  'tests/fixtures/.*:G703,G114'
  # G101 matches identifier and SQL column names (view_token, HeaderToken), not secret values. gitleaks checks values.
  'plugins/shop/catalog/migrations\.go:G101'
  'sdk/serve\.go:G101'
  # The query is a fixed SQL text (const cols, literal WHERE fragments, marks() placeholders). Search and ids are bound as ? arguments.
  'features/media/library\.go:G202'
  # The path is the data folder (-data flag, or the folder next to the executable) joined with the constant "config.json".
  'shared/config/config\.go:G304'
  # Re-runs this same executable (os.Executable) after a restart requested from the Module Manager.
  'core/cmd/vanicms/main\.go:G204'
  # Opens the server's own local address in the owner's browser. Command names are fixed and no shell is used.
  'shared/browser/browser\.go:G204'
  # Each of these handlers caps the request body with http.MaxBytesReader on the line before ParseMultipartForm.
  'features/(plugins/admin|media/media|backup/http)\.go:G120'
  # Cookies set Secure from httpx.IsHTTPS(r) (TLS or X-Forwarded-Proto). gosec G124 accepts only a literal true.
  'app/httpapi/language\.go:G124'
  'features/auth/(auth|login)\.go:G124'
  'shared/csrf/csrf\.go:G124'
  'shop/catalog/cart\.go:G124'
  'support/support/chat\.go:G124'
  # Redirect targets are checked to be a path on this site: start with "/", not "//", no backslash, no CR/LF.
  'app/httpapi/language\.go:G710'
  'features/media/library\.go:G710'
  # The command re-runs this executable with its own arguments; no outside input reaches it.
  'core/cmd/vanicms/main\.go:G702'
  # The IN clause is built only from "?" placeholders by marks(n); the values are bound as arguments.
  'features/media/library\.go:G701'
  # Media paths go through safePath, which keeps them inside the data folder.
  'features/media/(library|tools)\.go:G304'
  # Fetches are limited to http/https; the dialer refuses private, loopback, link-local and multicast addresses unless AllowLocalFetch.
  'features/media/tools\.go:G704'
  # Plugin and theme ids and file names are matched by a regex before they join a path; gosec taint analysis does not see the check.
  'features/plugins/(install|uninstall)\.go:G703'
  'features/theme/theme\.go:G703'
  # The socket path comes from VANI_SOCKET, set by the core. Only the owner's environment can change it.
  'sdk/serve\.go:G703'
  # The plugin binary is one the owner installed into the plugins folder; launching it is the feature.
  'features/plugins/manager\.go:G204'
  # The Secret is written to config.json, which is saved with mode 0600.
  'shared/config/config\.go:G117'
  # The icon name only selects a fixed entry in iconPaths; the HTML is built from constant strings.
  'core/web/icons\.go:G203'
  # The header and scope names are constants (X-Vani-Api-Scopes); no credential value is in this file.
  'sdk/apiauth\.go:G101'
  # The key file path is the folder of VANI_DB (set by the admin) joined with a constant name; created with O_EXCL and 0600.
  'plugins/(payments|webhooks)/.*keys\.go:G304,G703'
  # Provider calls use fixed host tables (paypalAPIs, the Stripe API constant); order and session ids are path-escaped.
  'plugins/payments/pay/(paypal|stripe)\.go:G704'
)
gosec_exclude_rules="$(IFS=';'; echo "${gosec_exceptions[*]}")"

echo "== govulncheck v1.1.4"
status=0
for m in "${modules[@]}"; do
  echo "-- $m"
  (cd "$m" && go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...) || status=$?
done

echo "== gosec $gosec_version (MEDIUM and HIGH)"
for m in "${modules[@]}"; do
  echo "-- $m"
  (cd "$m" && go run "$gosec_module/cmd/gosec@$gosec_version" -severity=medium -exclude-rules="$gosec_exclude_rules" ./...) || status=$?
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
