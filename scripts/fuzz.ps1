# Runs every fuzz target for a fixed time each, outside godog. See docs/fuzzing.md.
# Usage: powershell -ExecutionPolicy Bypass -File scripts\fuzz.ps1 -Seconds 300
param([int]$Seconds = 60)

$ErrorActionPreference = 'Continue'
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$go = 'D:\FPT\HTTPCapture\GO\bin\go.exe'
$root = Split-Path -Parent $PSScriptRoot

$targets = @(
    @{ dir = "$root\sdk";                 pkg = '.';                   fn = 'FuzzSlugify' },
    @{ dir = "$root\core";                pkg = './shared/imagex';     fn = 'FuzzProcess' },
    @{ dir = "$root\core";                pkg = './features/blocks';   fn = 'FuzzFilterHTML' },
    @{ dir = "$root\core";                pkg = './features/blocks';   fn = 'FuzzBlocks' },
    @{ dir = "$root\core";                pkg = './features/blocks';   fn = 'FuzzForm' },
    @{ dir = "$root\core";                pkg = './features/media';    fn = 'FuzzCleanName' },
    @{ dir = "$root\core";                pkg = './features/plugins';  fn = 'FuzzZipLayout' }
)

$failed = @()
foreach ($t in $targets) {
    Write-Output "== $($t.fn) ($($t.pkg)), $Seconds s"
    & $go -C $t.dir test -run='^$' "-fuzz=^$($t.fn)$" "-fuzztime=${Seconds}s" $t.pkg
    if ($LASTEXITCODE -ne 0) { $failed += $t.fn }
}

if ($failed.Count -gt 0) {
    Write-Output "FAILED: $($failed -join ', '). Failing inputs are in testdata\fuzz. Commit them after the fix."
    exit 1
}
Write-Output 'All fuzz targets passed.'
