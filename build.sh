#!/usr/bin/env bash
# Build for both platforms; never touches system config.
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p bin
echo "→ linux/amd64"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter ./cmd/dnsrouter

echo "→ windows/amd64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter.exe ./cmd/dnsrouter

# The desktop window is a separate binary: the service must stay cgo-free and
# headless, and the window uses GTK3 (Linux) or native Win32 controls (Windows).
echo "→ linux/amd64 desktop"
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter-app ./cmd/dnsrouter-app

echo "→ windows/amd64 desktop"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o bin/dnsrouter-app.exe ./cmd/dnsrouter-app

echo "→ test"
go test ./...

echo "OK:"
ls -lh bin/
