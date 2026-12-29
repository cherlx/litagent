# Builds core/epubcheck/epubcheck-runtime.zip: a jlink JRE + EPUBCheck. This
# runtime is embedded into every build (there is no lite variant), so run this
# once before building or testing (scripts/build.ps1 does it automatically).
#
#   powershell -ExecutionPolicy Bypass -File scripts/prepare-epubcheck-runtime.ps1
#
# Requires a full JDK (JAVA_HOME or jlink on PATH). The result is gitignored.

param(
    [string]$EpubcheckVersion = "5.3.0",
    [string]$JdkHome = $env:JAVA_HOME
)

$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.IO.Compression.FileSystem
$repo = Split-Path -Parent $PSScriptRoot
$out = Join-Path $repo "core\epubcheck\epubcheck-runtime.zip"
$work = Join-Path $env:TEMP "litagent-epubcheck-build"
Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force $work, (Join-Path $work "stage") | Out-Null

if (-not $JdkHome) {
    $jlink = Get-Command jlink -ErrorAction SilentlyContinue
    if (-not $jlink) { throw "jlink not found: set JAVA_HOME to a full JDK" }
    $JdkHome = Split-Path -Parent (Split-Path -Parent $jlink.Source)
}
$jlinkExe = Join-Path $JdkHome "bin\jlink.exe"
if (-not (Test-Path $jlinkExe)) { throw "jlink.exe not found in $JdkHome" }

# Pinned hashes; update together with $EpubcheckVersion. Refuse to download
# an unpinned version so a typo or override cannot bypass verification.
$expected = @{ "5.3.0" = "6c07e68584b2e2ce2f89fe06e1246dfead3eb36b46b340e7d93524f29dcff6c5" }
if (-not $expected.ContainsKey($EpubcheckVersion)) {
    throw "No pinned sha256 for EPUBCheck $EpubcheckVersion; add it before downloading"
}

$zip = Join-Path $work "epubcheck.zip"
$url = "https://github.com/w3c/epubcheck/releases/download/v$EpubcheckVersion/epubcheck-$EpubcheckVersion.zip"
Write-Host "Downloading $url"
Invoke-WebRequest -Uri $url -OutFile $zip

$actual = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
if ($actual -ne $expected[$EpubcheckVersion]) {
    throw "sha256 mismatch: $actual"
}

Expand-Archive -Path $zip -DestinationPath $work -Force
$src = Join-Path $work "epubcheck-$EpubcheckVersion"
if (-not (Test-Path $src)) { throw "unexpected archive layout in $zip" }
$stage = Join-Path $work "stage"
Copy-Item -Recurse -Force $src (Join-Path $stage "epubcheck")

Write-Host "Running jlink from $JdkHome"
& $jlinkExe `
    --add-modules java.se `
    --strip-debug --no-man-pages --no-header-files --compress=zip-6 `
    --output (Join-Path $stage "jre")
if ($LASTEXITCODE -ne 0) { throw "jlink failed with $LASTEXITCODE" }

if (Test-Path $out) { Remove-Item -Force $out }
[System.IO.Compression.ZipFile]::CreateFromDirectory(
    $stage, $out,
    [System.IO.Compression.CompressionLevel]::Optimal,
    $false)
Write-Host ("Wrote {0} ({1:N1} MB)" -f $out, ((Get-Item $out).Length / 1MB))
