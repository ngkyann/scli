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
    $Version = (Get-Content -Raw -Encoding UTF8 (Join-Path $RepoRoot 'Version')).Trim()
}
$Version = $Version.Trim().TrimStart([char]0xFEFF) -replace '^v', ''
if ($Version -notmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$') {
    throw "Invalid version '$Version'. Expected semantic version such as 0.1.7 (no leading zeros)."
}

$ManifestDir = Join-Path $RepoRoot "winget/manifests/n/ngkyann/scli/$Version"
if (-not (Test-Path -LiteralPath $ManifestDir)) {
    throw "Manifest directory not found: $ManifestDir"
}

$wingetCmd = Get-Command winget -ErrorAction SilentlyContinue
if (-not $wingetCmd) {
    $fallback = Join-Path $env:LOCALAPPDATA 'Microsoft\WindowsApps\winget.exe'
    if (Test-Path -LiteralPath $fallback) {
        $wingetCmd = @{ Source = $fallback }
    } else {
        throw "winget is not available in PATH. Run this script on Windows with App Installer installed."
    }
}

Write-Host "Validating manifest: $ManifestDir"
& $wingetCmd.Source validate --manifest $ManifestDir
if ($LASTEXITCODE -ne 0) {
    throw "winget validate failed with exit code $LASTEXITCODE"
}

if ($ValidateOnly) {
    Write-Host "Validation completed."
    exit 0
}

if (-not $SkipInstallTest) {
    Write-Host "Enabling local manifest installation..."
    & $wingetCmd.Source settings --enable LocalManifestFiles
    if ($LASTEXITCODE -ne 0) {
        throw "winget settings --enable LocalManifestFiles failed with exit code $LASTEXITCODE"
    }

    Write-Host "Testing local manifest installation..."
    & $wingetCmd.Source install --manifest $ManifestDir --accept-package-agreements --accept-source-agreements --disable-interactivity
    if ($LASTEXITCODE -ne 0) {
        throw "winget local install test failed with exit code $LASTEXITCODE"
    }
}

if (-not $Submit) {
    Write-Host "Manifest is ready. Re-run with -Submit to submit through wingetcreate."
    exit 0
}

if (-not (Get-Command wingetcreate -ErrorAction SilentlyContinue)) {
    throw "wingetcreate is not installed. Install with: winget install Microsoft.WingetCreate (or: dotnet tool install --global Microsoft.WingetCreate)"
}

$resolvedToken = if ($Token) { $Token } else { $env:WINGET_TOKEN }
$submitArgs = @('submit', '--no-open', $ManifestDir)
if ($PrTitle) {
    $submitArgs += @('--prtitle', $PrTitle)
}

$prevWcToken = $env:WINGET_CREATE_GITHUB_TOKEN
try {
    if ($resolvedToken) {
        $env:WINGET_CREATE_GITHUB_TOKEN = $resolvedToken
    }
    Write-Host "Submitting manifest with wingetcreate..."
    & wingetcreate @submitArgs
    if ($LASTEXITCODE -ne 0) {
        throw "wingetcreate submit failed with exit code $LASTEXITCODE"
    }
} finally {
    if ($null -eq $prevWcToken) {
        Remove-Item Env:WINGET_CREATE_GITHUB_TOKEN -ErrorAction SilentlyContinue
    } else {
        $env:WINGET_CREATE_GITHUB_TOKEN = $prevWcToken
    }
}
