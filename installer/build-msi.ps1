[CmdletBinding()]
param(
    [string]$Version,
    [ValidateSet('amd64', 'arm64', 'both')]
    [string]$Arch = 'both',
    [string]$BinDir = 'dist',
    [string]$OutDir = 'dist',
    [switch]$SkipGoBuild
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot

if (-not $Version) {
    $Version = (Get-Content -Raw -Encoding UTF8 (Join-Path $RepoRoot 'Version')).Trim()
}
$Version = $Version.Trim().TrimStart([char]0xFEFF) -replace '^v', ''
if ($Version -notmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$') {
    throw "Invalid MSI version '$Version'. Expected numeric semantic version such as 0.1.7 (no leading zeros)."
}
$vMaj = 0; $vMin = 0; $vPat = 0
if (-not [int]::TryParse($Matches[1], [ref]$vMaj) -or
    -not [int]::TryParse($Matches[2], [ref]$vMin) -or
    -not [int]::TryParse($Matches[3], [ref]$vPat)) {
    throw "MSI version '$Version' exceeds Windows Installer integer range."
}
if ($vMaj -gt 255 -or $vMin -gt 255 -or $vPat -gt 65535) {
    throw "MSI version '$Version' exceeds Windows Installer limits (0..255.0..255.0..65535)."
}

$wixCmd = Get-Command wix -ErrorAction SilentlyContinue
if (-not $wixCmd) {
    $dotnetWix = Join-Path $env:USERPROFILE '.dotnet\tools\wix.exe'
    if (Test-Path -LiteralPath $dotnetWix) {
        $wixCmd = @{ Source = $dotnetWix }
    } else {
        throw "WiX CLI ('wix') was not found in PATH. Install with: dotnet tool install --global wix"
    }
}

function Resolve-RepoPath {
    param([string]$PathValue)
    if ([System.IO.Path]::IsPathRooted($PathValue)) {
        return [System.IO.Path]::GetFullPath($PathValue)
    }
    return [System.IO.Path]::GetFullPath((Join-Path $RepoRoot $PathValue))
}

$ResolvedBinDir = Resolve-RepoPath $BinDir
$ResolvedOutDir = Resolve-RepoPath $OutDir
New-Item -ItemType Directory -Force -Path $ResolvedBinDir | Out-Null
New-Item -ItemType Directory -Force -Path $ResolvedOutDir | Out-Null

$WxsPath = Join-Path $PSScriptRoot 'scli.wxs'
$PublicTomlPath = Join-Path $RepoRoot 'public.toml'
$LicensePath = Join-Path $RepoRoot 'LICENSE'

foreach ($required in @($WxsPath, $PublicTomlPath, $LicensePath)) {
    if (-not (Test-Path -LiteralPath $required)) {
        throw "Required file not found: $required"
    }
}

$Repository = $env:SCLI_REPOSITORY_URL
if (-not $Repository) { $Repository = $env:SCLI_REPOSITORY }
if (-not $Repository -and (Get-Command git -ErrorAction SilentlyContinue)) {
    $prevEAP = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    $remote = git -C $RepoRoot remote get-url origin 2>$null
    $gitExit = $LASTEXITCODE
    $ErrorActionPreference = $prevEAP
    if ($gitExit -eq 0 -and $remote) {
        $remote = $remote.Trim()
        if ($remote -match '^git@github\.com:(.+)$') {
            $Repository = 'https://github.com/' + $Matches[1]
        } elseif ($remote -match '^https?://github\.com/(.+)$') {
            $Repository = 'https://github.com/' + $Matches[1]
        } else {
            $Repository = $remote
        }
    }
}
if (-not $Repository) { $Repository = 'https://github.com/ngkyann/scli' }
$Repository = $Repository.Trim() -replace '/+$', '' -replace '\.git$', '' -replace '/+$', ''
if ($Repository -match '[\s"'']') {
    throw "Invalid repository URL '$Repository' (must not contain whitespace or quotes)."
}

function Get-MsiProperty {
    param(
        [string]$MsiPath,
        [string]$PropertyName
    )

    $installer = $null
    $database = $null
    $view = $null
    $record = $null
    try {
        $installer = New-Object -ComObject WindowsInstaller.Installer
        $database = $installer.GetType().InvokeMember('OpenDatabase', 'InvokeMethod', $null, $installer, @($MsiPath, 0))
        $view = $database.GetType().InvokeMember('OpenView', 'InvokeMethod', $null, $database, @("SELECT Value FROM Property WHERE Property = '$PropertyName'"))
        $null = $view.GetType().InvokeMember('Execute', 'InvokeMethod', $null, $view, $null)
        $record = $view.GetType().InvokeMember('Fetch', 'InvokeMethod', $null, $view, $null)
        if (-not $record) {
            throw "Property '$PropertyName' not found in MSI: $MsiPath"
        }
        $value = $record.GetType().InvokeMember('StringData', 'GetProperty', $null, $record, 1)
        $null = $view.GetType().InvokeMember('Close', 'InvokeMethod', $null, $view, $null)
        return [string]$value
    } finally {
        foreach ($obj in @($record, $view, $database, $installer)) {
            if ($null -ne $obj) {
                [System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($obj) | Out-Null
            }
        }
    }
}

$targets = @()
if ($Arch -eq 'amd64' -or $Arch -eq 'both') {
    $targets += @{ GoArch = 'amd64'; WixArch = 'x64' }
}
if ($Arch -eq 'arm64' -or $Arch -eq 'both') {
    $targets += @{ GoArch = 'arm64'; WixArch = 'arm64' }
}

$metadataInstallers = [ordered]@{}
$commonUpgradeCode = ''

foreach ($t in $targets) {
    $exePath = Join-Path $ResolvedBinDir "scli-windows-$($t.GoArch).exe"
    if ($SkipGoBuild) {
        if (-not (Test-Path -LiteralPath $exePath)) {
            throw "Expected Windows binary not found: $exePath"
        }
    } else {
        Write-Host "Building $exePath ($Version)..."
        $prevGOOS = $env:GOOS
        $prevGOARCH = $env:GOARCH
        $prevCGO = $env:CGO_ENABLED
        try {
            $env:GOOS = 'windows'
            $env:GOARCH = $t.GoArch
            $env:CGO_ENABLED = '0'
            Push-Location $RepoRoot
            go build -trimpath `
                -ldflags "-s -w -X main.appVersion=$Version -X main.appRepository=$Repository" `
                -o $exePath .
            if ($LASTEXITCODE -ne 0) {
                throw "go build failed for windows/$($t.GoArch) with exit code $LASTEXITCODE"
            }
        } finally {
            Pop-Location
            $env:GOOS = $prevGOOS
            $env:GOARCH = $prevGOARCH
            $env:CGO_ENABLED = $prevCGO
        }
    }

    $msiName = "scli-windows-$($t.GoArch).msi"
    $msiPath = Join-Path $ResolvedOutDir $msiName
    Write-Host "Building MSI $msiName (arch=$($t.WixArch), version=$Version)..."

    & $wixCmd.Source build `
        -arch $t.WixArch `
        -d "Version=$Version" `
        -d "ExePath=$exePath" `
        -d "PublicTomlPath=$PublicTomlPath" `
        -d "LicensePath=$LicensePath" `
        -pdbtype none `
        -o $msiPath `
        $WxsPath
    if ($LASTEXITCODE -ne 0) {
        throw "wix build failed for $msiName with exit code $LASTEXITCODE"
    }

    $productCode = Get-MsiProperty -MsiPath $msiPath -PropertyName 'ProductCode'
    $upgradeCode = Get-MsiProperty -MsiPath $msiPath -PropertyName 'UpgradeCode'
    if ($commonUpgradeCode -and $commonUpgradeCode -ne $upgradeCode) {
        throw "UpgradeCode mismatch between architectures: '$commonUpgradeCode' vs '$upgradeCode'"
    }
    $commonUpgradeCode = $upgradeCode
    $sha256 = (Get-FileHash -LiteralPath $msiPath -Algorithm SHA256).Hash.ToUpperInvariant()

    Write-Host "  -> $msiName | ProductCode=$productCode | SHA256=$sha256"
    $metadataInstallers[$t.WixArch] = [ordered]@{
        file         = $msiName
        go_arch      = $t.GoArch
        product_code = $productCode
        upgrade_code = $upgradeCode
        sha256       = $sha256
    }
}

$metadata = [ordered]@{
    version      = $Version
    upgrade_code = $commonUpgradeCode
    installers   = $metadataInstallers
}

$metadataPath = Join-Path $ResolvedOutDir 'msi-metadata.json'
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($metadataPath, ($metadata | ConvertTo-Json -Depth 5), $Utf8NoBom)
Write-Host "MSI metadata written to $metadataPath"
