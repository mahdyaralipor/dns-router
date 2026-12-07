# Build dnsrouter.exe for Windows. Does not touch system config.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

New-Item -ItemType Directory -Force -Path bin | Out-Null
Write-Host "-> windows/amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w" -o bin/dnsrouter.exe ./cmd/dnsrouter
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "-> windows/amd64 desktop"
go build -trimpath -ldflags "-s -w -H windowsgui" -o bin/dnsrouter-app.exe ./cmd/dnsrouter-app
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "-> test"
go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "OK: bin\dnsrouter.exe, bin\dnsrouter-app.exe"
