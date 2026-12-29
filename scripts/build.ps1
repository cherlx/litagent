# Builds litagent (the single, full build with EPUBCheck/JRE embedded) and
# always injects the date version into the exe:
#   wails build -ldflags "-X main.version=YYYY.MM.DD"
#
# The only binary kept in build/bin is build/bin/litagent-YYYY.MM.DD.exe; Wails'
# undated intermediate litagent.exe and binaries from previous dates are removed.
#
# Usage:
#   powershell -ExecutionPolicy Bypass -File scripts/build.ps1
#   powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -Version 2026.12.29
#   powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -Archive
#
# -Archive additionally creates dist/litagent-YYYY.MM.DD-windows-amd64.zip with
# the same dated exe and wallpaper/ inside (no "full"/"lite" suffix).

param(
    [string]$Version = (Get-Date -Format "yyyy.MM.dd"),
    [switch]$Archive,
    [switch]$SkipRuntimeSetup
)

$ErrorActionPreference = "Stop"
$Version = $Version.Trim()
if ($Version -notmatch '^\d{4}\.\d{2}\.\d{2}$') {
    throw "Version must be a date in YYYY.MM.DD format, got '$Version'"
}

$repo = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $repo

$runtime = Join-Path $repo "core\epubcheck\epubcheck-runtime.zip"
if (-not (Test-Path -LiteralPath $runtime)) {
    if ($SkipRuntimeSetup) {
        throw "EPUBCheck runtime not found: $runtime (run scripts/prepare-epubcheck-runtime.ps1 first)"
    }
    & powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $repo "scripts\prepare-epubcheck-runtime.ps1")
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $runtime)) {
        throw "Failed to prepare the embedded EPUBCheck runtime"
    }
}

$wails = Get-Command wails -ErrorAction SilentlyContinue
if (-not $wails) {
    throw "wails CLI not found. Install it with: go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1"
}

& wails build -ldflags "-X main.version=$Version"
if ($LASTEXITCODE -ne 0) {
    throw "wails build failed with exit code $LASTEXITCODE"
}

$bin = Join-Path $repo "build\bin"
$raw = Join-Path $bin "litagent.exe"
$exe = Join-Path $bin ("litagent-{0}.exe" -f $Version)
if (-not (Test-Path -LiteralPath $raw)) {
    throw "Built exe not found: $raw"
}
Get-ChildItem -LiteralPath $bin -Filter "litagent-*.exe" -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -ne (Split-Path -Leaf $exe) } |
    Remove-Item -Force
Move-Item -LiteralPath $raw -Destination $exe -Force
Write-Host ("Built {0} (litagent {1})" -f $exe, $Version)

if ($Archive) {
    $dist = Join-Path $repo "dist"
    New-Item -ItemType Directory -Path $dist -Force | Out-Null
    $zip = Join-Path $dist ("litagent-{0}-windows-amd64.zip" -f $Version)
    if (Test-Path -LiteralPath $zip) { Remove-Item -LiteralPath $zip -Force }

    $stage = Join-Path ([IO.Path]::GetTempPath()) ("litagent-archive-" + [Guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    try {
        Copy-Item -LiteralPath $exe -Destination (Join-Path $stage (Split-Path -Leaf $exe))
        $wallpaper = Join-Path $repo "build\bin\wallpaper"
        if (Test-Path -LiteralPath $wallpaper) {
            Copy-Item -LiteralPath $wallpaper -Destination (Join-Path $stage "wallpaper") -Recurse
        }
        Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip -Force
    } finally {
        Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
    }
    Write-Host ("Archive: {0}" -f $zip)
}
