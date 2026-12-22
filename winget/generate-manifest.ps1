[CmdletBinding()]
param(
    [string]$Version,
    [string]$ChecksumsFile
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot

if (-not $Version) {
    $Version = (Get-Content -Raw (Join-Path $RepoRoot 'Version')).Trim()
}
$Version = $Version.Trim().TrimStart('v')
if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Invalid version '$Version'. Expected semantic version such as 0.1.0."
}

$TemporaryChecksums = $null
if (-not $ChecksumsFile) {
    foreach ($candidate in @(
            (Join-Path $RepoRoot 'checksums.txt'),
            (Join-Path $PSScriptRoot 'checksums.txt')
        )) {
        if (Test-Path -LiteralPath $candidate) {
            $ChecksumsFile = $candidate
            break
        }
    }
}

if (-not $ChecksumsFile) {
    $url = "https://github.com/ngkyann/scli/releases/download/v$Version/checksums.txt"
    $TemporaryChecksums = Join-Path ([System.IO.Path]::GetTempPath()) "scli-$Version-checksums.txt"
    Write-Host "Downloading $url"
    Invoke-WebRequest -Uri $url -OutFile $TemporaryChecksums -UseBasicParsing
    $ChecksumsFile = $TemporaryChecksums
}

if (-not (Test-Path -LiteralPath $ChecksumsFile)) {
    throw "checksums.txt not found: $ChecksumsFile"
}

function Get-AssetSha256 {
    param([string]$FileName)

    $escaped = [regex]::Escape($FileName)
    $pattern = '^\s*([0-9A-Fa-f]{64})\s+\*?' + $escaped + '\s*$'
    $line = Get-Content -LiteralPath $ChecksumsFile | Where-Object {
        $_ -match $pattern
    } | Select-Object -First 1

    if (-not $line) {
        throw "SHA256 for $FileName was not found in $ChecksumsFile"
    }

    $match = [regex]::Match($line, '^\s*([0-9A-Fa-f]{64})')
    return $match.Groups[1].Value.ToLowerInvariant()
}

$X64Sha = Get-AssetSha256 'scli-windows-amd64.exe'
$Arm64Sha = Get-AssetSha256 'scli-windows-arm64.exe'

$ManifestDir = Join-Path $RepoRoot "winget/manifests/n/ngkyann/scli/$Version"
New-Item -ItemType Directory -Force -Path $ManifestDir | Out-Null

$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)

$VersionManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.version.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.9.0
"@

$InstallerManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.installer.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
InstallerType: portable
Commands:
  - scli
Installers:
  - Architecture: x64
    InstallerUrl: https://github.com/ngkyann/scli/releases/download/v$Version/scli-windows-amd64.exe
    InstallerSha256: $X64Sha
  - Architecture: arm64
    InstallerUrl: https://github.com/ngkyann/scli/releases/download/v$Version/scli-windows-arm64.exe
    InstallerSha256: $Arm64Sha
ManifestType: installer
ManifestVersion: 1.9.0
"@

$LocaleManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.defaultLocale.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
PackageLocale: en-US
Publisher: ngkyann
PackageName: scli
License: MIT
ShortDescription: "Shortcut CLI \u2014 bi\u1ebfn l\u1ec7nh d\u00e0i th\u00e0nh l\u1ec7nh ng\u1eafn"
Description: scli is a command-line tool that turns frequently used shell commands into short shortcuts. It supports public and project-private dictionaries, required and default placeholders, typed input, logging, updates, and shell/editor overrides.
Moniker: scli
Tags:
    - cli
    - shortcut
    - alias
    - productivity
ManifestType: defaultLocale
ManifestVersion: 1.9.0
"@

[System.IO.File]::WriteAllText((Join-Path $ManifestDir 'ngkyann.scli.yaml'), $VersionManifest, $Utf8NoBom)
[System.IO.File]::WriteAllText((Join-Path $ManifestDir 'ngkyann.scli.installer.yaml'), $InstallerManifest, $Utf8NoBom)
[System.IO.File]::WriteAllText((Join-Path $ManifestDir 'ngkyann.scli.locale.en-US.yaml'), $LocaleManifest, $Utf8NoBom)

if ($TemporaryChecksums -and (Test-Path -LiteralPath $TemporaryChecksums)) {
    Remove-Item -LiteralPath $TemporaryChecksums -Force
}

Write-Host "Winget manifest created successfully for scli $Version"
Write-Host $ManifestDir
