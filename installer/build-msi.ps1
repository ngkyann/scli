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
    $Version = (Get-Content -Raw (Join-Path $RepoRoot 'Version')).Trim()
}
$Version = $Version.Trim().TrimStart('v')
if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Invalid MSI version '$Version'. Expected numeric semantic version such as 0.1.5."
}

$wixCmd = Get-Command wix -ErrorAction SilentlyContinue
if (-not $wixCmd) {
    throw "WiX CLI ('wix') was not found in PATH. Install with: dotnet tool install --global wix"
}

function Resolve-RepoPath {
    param([string]$PathValue)
    if ([System.IO.Path]::IsPathRooted($PathValue)) {
        return $PathValue
    }
    return Join-Path $RepoRoot $PathValue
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
if (-not $Repository) {
    $remote = git -C $RepoRoot remote get-url origin 2>$null
    if ($LASTEXITCODE -eq 0 -and $remote) {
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
$Repository = $Repository.Trim() -replace '/+$', '' -replace '\.git$', ''

function Get-MsiProperty {
    param(
        [string]$MsiPath,
        [string]$PropertyName
    )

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
    [System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($record) | Out-Null
    [System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($view) | Out-Null
    [System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($database) | Out-Null
    [System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($installer) | Out-Null
    return [string]$value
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
    if (-not (Test-Path -LiteralPath $exePath)) {
        if ($SkipGoBuild) {
            throw "Expected Windows binary not found: $exePath"
        }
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
    $commonUpgradeCode = $upgradeCode
    $sha256 = (Get-FileHash -LiteralPath $msiPath -Algorithm SHA256).Hash.ToLowerInvariant()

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
