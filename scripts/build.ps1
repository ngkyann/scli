$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

if ($env:SCLI_VERSION) {
  $Version = $env:SCLI_VERSION
} elseif ($env:VERSION) {
  $Version = $env:VERSION
} else {
  $Version = (Get-Content -Raw -Encoding UTF8 Version).Trim()
}
$Version = $Version.Trim().TrimStart([char]0xFEFF) -replace '^v', ''
$semverRe = '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$'
if ($Version -notmatch $semverRe) {
  throw "Invalid version '$Version' (expected SemVer 2.0.0)."
}

$Repository = $env:SCLI_REPOSITORY_URL
if (-not $Repository) { $Repository = $env:SCLI_REPOSITORY }
if (-not $Repository -and (Get-Command git -ErrorAction SilentlyContinue)) {
  $prevEAP = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  $remote = git remote get-url origin 2>$null
  $gitExit = $LASTEXITCODE
  $ErrorActionPreference = $prevEAP
  if ($gitExit -eq 0 -and $remote) {
    $remote = $remote.Trim()
    if ($remote -match '^git@github\.com:(.+)$') {
      $Repository = 'https://github.com/' + $Matches[1]
    }
    elseif ($remote -match '^https?://github\.com/(.+)$') {
      $Repository = 'https://github.com/' + $Matches[1]
    }
    else {
      $Repository = $remote
    }
  }
}
if (-not $Repository) { $Repository = 'https://github.com/ngkyann/scli' }
$Repository = $Repository.Trim() -replace '/+$', '' -replace '\.git$', '' -replace '/+$', ''
if ($Repository -match '[\s"'']') {
  throw "Invalid repository URL '$Repository' (must not contain whitespace or quotes)."
}

New-Item -ItemType Directory -Force -Path dist | Out-Null
Copy-Item -Force public.toml dist/

go mod verify
if ($LASTEXITCODE -ne 0) { throw "go mod verify failed: $LASTEXITCODE" }

go test ./...
if ($LASTEXITCODE -ne 0) { throw "Tests failed: $LASTEXITCODE" }

$targets = @(
  @{ OS = 'windows'; ARCH = 'amd64'; Ext = '.exe' },
  @{ OS = 'windows'; ARCH = 'arm64'; Ext = '.exe' },
  @{ OS = 'linux'; ARCH = 'amd64'; Ext = '' },
  @{ OS = 'linux'; ARCH = 'arm64'; Ext = '' },
  @{ OS = 'darwin'; ARCH = 'amd64'; Ext = '' },
  @{ OS = 'darwin'; ARCH = 'arm64'; Ext = '' }
)

$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
$prevCGO = $env:CGO_ENABLED
try {
  foreach ($target in $targets) {
    $env:GOOS = $target.OS
    $env:GOARCH = $target.ARCH
    $env:CGO_ENABLED = '0'
    $out = "dist/scli-$($target.OS)-$($target.ARCH)$($target.Ext)"
    Write-Host "Building $out ($Version)"
    go build -trimpath `
      -ldflags "-s -w -X main.appVersion=$Version -X main.appRepository=$Repository" `
      -o $out .
    if ($LASTEXITCODE -ne 0) { throw "Build failed: $out" }
  }
} finally {
  $env:GOOS = $prevGOOS
  $env:GOARCH = $prevGOARCH
  $env:CGO_ENABLED = $prevCGO
}

Write-Host 'Release assets written to dist/'
Write-Host "Version: $Version"
Write-Host "Repository: $Repository"
