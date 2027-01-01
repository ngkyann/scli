[CmdletBinding()]
param(
    [string]$Version,
    [switch]$ValidateOnly,
    [switch]$SkipInstallTest,
    [switch]$Submit,
    [string]$Token,
    [string]$PrTitle
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot

if (-not $Version) {
    $Version = (Get-Content -Raw (Join-Path $RepoRoot 'Version')).Trim().TrimStart('v')
}

$ManifestDir = Join-Path $RepoRoot "winget/manifests/n/ngkyann/scli/$Version"
if (-not (Test-Path -LiteralPath $ManifestDir)) {
    throw "Manifest directory not found: $ManifestDir"
}

if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
    throw "winget is not available in PATH. Run this script on Windows with App Installer installed."
}

Write-Host "Validating manifest: $ManifestDir"
winget validate --manifest $ManifestDir
if ($LASTEXITCODE -ne 0) {
    throw "winget validate failed with exit code $LASTEXITCODE"
}

if (-not $SkipInstallTest) {
    Write-Host "Enabling local manifest installation..."
    winget settings --enable LocalManifestFiles

    Write-Host "Testing local manifest installation..."
    winget install --manifest $ManifestDir --accept-package-agreements --accept-source-agreements --disable-interactivity
    if ($LASTEXITCODE -ne 0) {
        throw "winget local install test failed with exit code $LASTEXITCODE"
    }
}

if ($ValidateOnly) {
    Write-Host "Validation completed."
    exit 0
}

if (-not $Submit) {
    Write-Host "Manifest is ready. Re-run with -Submit to submit through wingetcreate."
    exit 0
}

if (-not (Get-Command wingetcreate -ErrorAction SilentlyContinue)) {
    throw "wingetcreate is not installed. Install with: winget install Microsoft.WingetCreate (or: dotnet tool install --global Microsoft.WingetCreate)"
}

$submitArgs = @('submit', $ManifestDir)
if ($PrTitle) {
    $submitArgs += @('--prtitle', $PrTitle)
}
if ($Token) {
    $submitArgs += @('--token', $Token)
}

Write-Host "Submitting manifest with wingetcreate..."
& wingetcreate @submitArgs
if ($LASTEXITCODE -ne 0) {
    throw "wingetcreate submit failed with exit code $LASTEXITCODE"
}
