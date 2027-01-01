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
    } elseif ($remote -match '^https?://github\.com/(.+)$') {
      $Repository = 'https://github.com/' + $Matches[1]
    } else {
      $Repository = $remote
    }
  }
}
if (-not $Repository) { $Repository = 'https://github.com/ngkyann/scli' }
$Repository = $Repository.Trim() -replace '/+$', '' -replace '\.git$', ''

$env:CGO_ENABLED = '0'

Write-Host 'Resolving Go dependencies...'
go mod verify
if ($LASTEXITCODE -ne 0) { throw "go mod verify failed: $LASTEXITCODE" }

Write-Host 'Running tests...'
go test ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed: $LASTEXITCODE" }

Write-Host "Building SCLI $Version for Windows..."
go build -trimpath `
  -ldflags "-s -w -X main.appVersion=$Version -X main.appRepository=$Repository" `
  -o scli.exe .
if ($LASTEXITCODE -ne 0) { throw "go build failed: $LASTEXITCODE" }

Write-Host "Done: $RepoRoot\scli.exe"
Write-Host 'Run: .\scli.exe version'