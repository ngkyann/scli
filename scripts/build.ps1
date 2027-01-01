$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

$Version = (Get-Content -Raw Version).Trim()
if ($env:SCLI_VERSION) { $Version = $env:SCLI_VERSION }
elseif ($env:VERSION) { $Version = $env:VERSION }

$Repository = $env:SCLI_REPOSITORY_URL
if (-not $Repository) { $Repository = $env:SCLI_REPOSITORY }
if (-not $Repository) {
  $remote = git remote get-url origin 2>$null
  if ($LASTEXITCODE -eq 0 -and $remote) {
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
$Repository = $Repository.Trim() -replace '/+$', '' -replace '\.git$', ''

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

Write-Host 'Release assets written to dist/'
Write-Host "Version: $Version"
Write-Host "Repository: $Repository"