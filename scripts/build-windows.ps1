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

$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
$prevCGO = $env:CGO_ENABLED
try {
  Write-Host 'Verifying Go dependencies...'
  go mod verify
  if ($LASTEXITCODE -ne 0) { throw "go mod verify failed: $LASTEXITCODE" }

  Write-Host 'Running tests (host platform)...'
  go test ./...
  if ($LASTEXITCODE -ne 0) { throw "go test failed: $LASTEXITCODE" }

  $env:GOOS = 'windows'
  $env:GOARCH = ''
  $env:CGO_ENABLED = '0'

  Write-Host "Building SCLI $Version for Windows..."
  go build -trimpath `
    -ldflags "-s -w -X main.appVersion=$Version -X main.appRepository=$Repository" `
    -o scli.exe .
  if ($LASTEXITCODE -ne 0) { throw "go build failed: $LASTEXITCODE" }
} finally {
  $env:GOOS = $prevGOOS
  $env:GOARCH = $prevGOARCH
  $env:CGO_ENABLED = $prevCGO
}

Write-Host "Done: $RepoRoot\scli.exe"
Write-Host 'Run: .\scli.exe version'
