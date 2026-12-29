[CmdletBinding()]
param(
    [string]$Version,
    [ValidateSet('auto', 'wix', 'portable')]
    [string]$InstallerType = 'auto',
    [string]$ChecksumsFile,
    [string]$MsiMetadataFile
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot

if ($PSVersionTable.PSVersion.Major -lt 6) {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
}

if (-not $Version) {
    $Version = (Get-Content -Raw -Encoding UTF8 (Join-Path $RepoRoot 'Version')).Trim()
}
$Version = $Version.Trim().TrimStart([char]0xFEFF) -replace '^v', ''
if ($Version -notmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$') {
    throw "Invalid version '$Version'. Expected semantic version such as 0.1.8 (no leading zeros)."
}

$RepoUrl = 'https://github.com/ngkyann/scli'
if ($env:SCLI_REPOSITORY_URL) {
    $RepoUrl = $env:SCLI_REPOSITORY_URL.Trim() -replace '/+$', '' -replace '\.git$', '' -replace '/+$', ''
} elseif ($env:GITHUB_REPOSITORY) {
    $RepoUrl = 'https://github.com/' + $env:GITHUB_REPOSITORY.Trim().Trim('/')
}
$ReleaseBaseUrl = "$RepoUrl/releases/download/v$Version"
$ReleaseNotesUrl = "$RepoUrl/releases/tag/v$Version"

$TempFiles = @()
try {
    if (-not $ChecksumsFile) {
        foreach ($candidate in @(
                (Join-Path $RepoRoot 'dist/checksums.txt'),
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
        $url = "$ReleaseBaseUrl/checksums.txt"
        $tmpChecksums = Join-Path ([System.IO.Path]::GetTempPath()) ("scli-$Version-" + [guid]::NewGuid().ToString('N').Substring(0,8) + "-checksums.txt")
        Write-Host "Downloading $url"
        Invoke-WebRequest -Uri $url -OutFile $tmpChecksums -UseBasicParsing
        $ChecksumsFile = $tmpChecksums
        $TempFiles += $tmpChecksums
    }

    if (-not (Test-Path -LiteralPath $ChecksumsFile)) {
        throw "checksums.txt not found: $ChecksumsFile"
    }

    if (-not $MsiMetadataFile) {
        foreach ($candidate in @(
                (Join-Path $RepoRoot 'dist/msi-metadata.json'),
                (Join-Path $RepoRoot 'msi-metadata.json'),
                (Join-Path $PSScriptRoot 'msi-metadata.json')
            )) {
            if (Test-Path -LiteralPath $candidate) {
                $MsiMetadataFile = $candidate
                break
            }
        }
    }

    function Get-AssetSha256 {
        param([string]$FileName)

        $escaped = [regex]::Escape($FileName)
        $pattern = '^\s*([0-9A-Fa-f]{64})\s+\*?(?:\./)?' + $escaped + '\s*$'
        $matchesLines = @(Get-Content -LiteralPath $ChecksumsFile | Where-Object {
            $_ -match $pattern
        })

        if ($matchesLines.Count -eq 0) {
            return $null
        }
        $hashes = @($matchesLines | ForEach-Object {
            [regex]::Match($_, '^\s*([0-9A-Fa-f]{64})').Groups[1].Value.ToUpperInvariant()
        } | Select-Object -Unique)
        if ($hashes.Count -gt 1) {
            throw "Conflicting duplicate SHA256 entries for $FileName in $ChecksumsFile."
        }
        return $hashes[0]
    }

    if ($InstallerType -eq 'auto') {
        $hasX64Msi = [bool](Get-AssetSha256 'scli-windows-amd64.msi')
        $hasArm64Msi = [bool](Get-AssetSha256 'scli-windows-arm64.msi')
        if ($hasX64Msi -and $hasArm64Msi) {
            $InstallerType = 'wix'
        } else {
            $InstallerType = 'portable'
        }
    }

    if ($InstallerType -eq 'wix') {
        if (-not $MsiMetadataFile) {
            $metaUrl = "$ReleaseBaseUrl/msi-metadata.json"
            $tmpMeta = Join-Path ([System.IO.Path]::GetTempPath()) ("scli-$Version-" + [guid]::NewGuid().ToString('N').Substring(0,8) + "-msi-metadata.json")
            Write-Host "Downloading $metaUrl"
            Invoke-WebRequest -Uri $metaUrl -OutFile $tmpMeta -UseBasicParsing
            $MsiMetadataFile = $tmpMeta
            $TempFiles += $tmpMeta
        }
        if (-not (Test-Path -LiteralPath $MsiMetadataFile)) {
            throw "msi-metadata.json not found: $MsiMetadataFile"
        }

        $msiMeta = Get-Content -Raw -Encoding UTF8 -LiteralPath $MsiMetadataFile | ConvertFrom-Json
        if ([string]$msiMeta.version -ne $Version) {
            throw "msi-metadata.json version '$($msiMeta.version)' does not match target version '$Version'."
        }
        $X64Sha = Get-AssetSha256 'scli-windows-amd64.msi'
        $Arm64Sha = Get-AssetSha256 'scli-windows-arm64.msi'
        if (-not $X64Sha -or -not $Arm64Sha) {
            throw "Missing MSI SHA256 entries in checksums.txt for scli-windows-amd64.msi or scli-windows-arm64.msi."
        }
        $X64MetaSha = ([string]$msiMeta.installers.x64.sha256).ToUpperInvariant()
        $Arm64MetaSha = ([string]$msiMeta.installers.arm64.sha256).ToUpperInvariant()
        if (-not $X64MetaSha -or -not $Arm64MetaSha) {
            throw "msi-metadata.json is missing sha256 for x64 or arm64 installer."
        }
        if ($X64Sha -ne $X64MetaSha) {
            throw "x64 MSI SHA256 mismatch between checksums.txt ($X64Sha) and msi-metadata.json ($X64MetaSha)."
        }
        if ($Arm64Sha -ne $Arm64MetaSha) {
            throw "arm64 MSI SHA256 mismatch between checksums.txt ($Arm64Sha) and msi-metadata.json ($Arm64MetaSha)."
        }
        if ($X64Sha -notmatch '^[0-9A-F]{64}$' -or $Arm64Sha -notmatch '^[0-9A-F]{64}$') {
            throw "Missing or invalid MSI SHA256 hashes for x64 or arm64."
        }

        $X64ProductCode = [string]$msiMeta.installers.x64.product_code
        $Arm64ProductCode = [string]$msiMeta.installers.arm64.product_code
        $UpgradeCode = [string]$msiMeta.upgrade_code
        $guidRE = '^\{[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\}$'
        if ($X64ProductCode -notmatch $guidRE -or $Arm64ProductCode -notmatch $guidRE -or $UpgradeCode -notmatch $guidRE) {
            throw "msi-metadata.json is missing or has malformed ProductCode/UpgradeCode GUID."
        }
        if ($X64ProductCode.ToUpperInvariant() -eq $Arm64ProductCode.ToUpperInvariant()) {
            throw "x64 and arm64 MSIs must have distinct ProductCode GUIDs."
        }

        $InstallerManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.installer.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
InstallerType: wix
Scope: user
UpgradeBehavior: install
Commands:
  - scli
Installers:
  - Architecture: x64
    InstallerUrl: $ReleaseBaseUrl/scli-windows-amd64.msi
    InstallerSha256: $X64Sha
    ProductCode: '$X64ProductCode'
    AppsAndFeaturesEntries:
      - DisplayName: SCLI
        Publisher: ngkyann
        DisplayVersion: $Version
        ProductCode: '$X64ProductCode'
        UpgradeCode: '$UpgradeCode'
  - Architecture: arm64
    InstallerUrl: $ReleaseBaseUrl/scli-windows-arm64.msi
    InstallerSha256: $Arm64Sha
    ProductCode: '$Arm64ProductCode'
    AppsAndFeaturesEntries:
      - DisplayName: SCLI
        Publisher: ngkyann
        DisplayVersion: $Version
        ProductCode: '$Arm64ProductCode'
        UpgradeCode: '$UpgradeCode'
ManifestType: installer
ManifestVersion: 1.9.0
"@
    } else {
        $X64Sha = Get-AssetSha256 'scli-windows-amd64.exe'
        $Arm64Sha = Get-AssetSha256 'scli-windows-arm64.exe'
        if (-not $X64Sha) { throw "SHA256 for scli-windows-amd64.exe was not found in $ChecksumsFile" }
        if (-not $Arm64Sha) { throw "SHA256 for scli-windows-arm64.exe was not found in $ChecksumsFile" }

        $InstallerManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.installer.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
InstallerType: portable
Commands:
  - scli
Installers:
  - Architecture: x64
    InstallerUrl: $ReleaseBaseUrl/scli-windows-amd64.exe
    InstallerSha256: $X64Sha
  - Architecture: arm64
    InstallerUrl: $ReleaseBaseUrl/scli-windows-arm64.exe
    InstallerSha256: $Arm64Sha
ManifestType: installer
ManifestVersion: 1.9.0
"@
    }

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

    $LocaleEnManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.defaultLocale.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
PackageLocale: en-US
Publisher: ngkyann
PublisherUrl: $RepoUrl
PublisherSupportUrl: $RepoUrl/issues
PackageName: scli
PackageUrl: $RepoUrl
License: MIT
LicenseUrl: $RepoUrl/blob/main/LICENSE
Copyright: Copyright (c) 2026 ngkyann
ShortDescription: Shortcut CLI to turn long shell commands into short reusable aliases.
Description: scli is a lightweight, single-binary command-line tool that turns frequently used shell commands into short shortcuts. It supports public and project-private dictionaries, required and default placeholders, typed input, secret redaction, structured logging, SHA256-verified self-updates, diagnostics, shell completions, an interactive sandbox tutorial, and shell/editor overrides.
Moniker: scli
Tags:
  - cli
  - shortcut
  - alias
  - productivity
ReleaseNotesUrl: $ReleaseNotesUrl
ManifestType: defaultLocale
ManifestVersion: 1.9.0
"@

    $LocaleViManifest = @"
# yaml-language-server: `$schema=https://aka.ms/winget-manifest.locale.1.9.0.schema.json

PackageIdentifier: ngkyann.scli
PackageVersion: $Version
PackageLocale: vi-VN
Publisher: ngkyann
PublisherUrl: $RepoUrl
PublisherSupportUrl: $RepoUrl/issues
PackageName: scli
PackageUrl: $RepoUrl
License: MIT
LicenseUrl: $RepoUrl/blob/main/LICENSE
Copyright: Copyright (c) 2026 ngkyann
ShortDescription: "Shortcut CLI \u2014 bi\u1ebfn l\u1ec7nh shell d\u00e0i th\u00e0nh shortcut ng\u1eafn g\u1ecdn."
Description: "scli bi\u1ebfn c\u00e1c chu\u1ed7i l\u1ec7nh shell l\u1eb7p l\u1ea1i th\u00e0nh shortcut ng\u1eafn. H\u1ed7 tr\u1ee3 t\u1eeb \u0111i\u1ec3n public v\u00e0 private theo project, placeholder b\u1eaft bu\u1ed9c/m\u1eb7c \u0111\u1ecbnh, nh\u1eadp li\u1ec7u c\u00f3 ki\u1ec3u, che d\u1eef li\u1ec7u nh\u1ea1y c\u1ea3m, log JSON, t\u1ef1 c\u1eadp nh\u1eadt c\u00f3 x\u00e1c th\u1ef1c SHA256, doctor, tutorial sandbox v\u00e0 Tab completion."
ReleaseNotesUrl: $ReleaseNotesUrl
ManifestType: locale
ManifestVersion: 1.9.0
"@

    $writeLF = { param($p, $content) [System.IO.File]::WriteAllText($p, (($content -replace "`r`n", "`n").TrimEnd("`n") + "`n"), $Utf8NoBom) }
    & $writeLF (Join-Path $ManifestDir 'ngkyann.scli.yaml') $VersionManifest
    & $writeLF (Join-Path $ManifestDir 'ngkyann.scli.installer.yaml') $InstallerManifest
    & $writeLF (Join-Path $ManifestDir 'ngkyann.scli.locale.en-US.yaml') $LocaleEnManifest
    & $writeLF (Join-Path $ManifestDir 'ngkyann.scli.locale.vi-VN.yaml') $LocaleViManifest

    Write-Host "Winget manifest created successfully for scli $Version (InstallerType=$InstallerType)"
    Write-Host $ManifestDir
} finally {
    foreach ($tmp in $TempFiles) {
        if ($tmp -and (Test-Path -LiteralPath $tmp)) {
            Remove-Item -LiteralPath $tmp -Force
        }
    }
}
