$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$Version = (Get-Content -Raw Version).Trim()
if ($env:VERSION) { $Version = $env:VERSION }

$Repository = $env:SCLI_REPOSITORY
if (-not $Repository) {
  $remote = git remote get-url origin 2>$null
  if ($LASTEXITCODE -eq 0 -and $remote) {
    $Repository = $remote.Trim() -replace '^https?://github\.com/', '' -replace '^git@github\.com:', '' -replace '\.git$', '' -replace '/$', ''
  }
}
if (-not $Repository) { $Repository = 'unknown' }

$env:CGO_ENABLED = '0'

Write-Host 'Resolving Go dependencies...'
go mod tidy
if ($LASTEXITCODE -ne 0) { throw "go mod tidy failed: $LASTEXITCODE" }

Write-Host 'Running tests...'
go test ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed: $LASTEXITCODE" }

Write-Host "Building SCLI $Version for Windows..."
go build -trimpath `
  -ldflags "-s -w -X main.appVersion=$Version -X main.appRepository=$Repository" `
  -o scli.exe .
if ($LASTEXITCODE -ne 0) { throw "go build failed: $LASTEXITCODE" }

Write-Host "Done: $PSScriptRoot\scli.exe"
Write-Host 'Run: .\scli.exe version'