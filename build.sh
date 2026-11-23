#!/usr/bin/env bash
# Build for both platforms; never touches system config.
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p bin
echo "→ linux/amd64"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter ./cmd/dnsrouter

echo "→ windows/amd64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter.exe ./cmd/dnsrouter

echo "→ test"
go test ./...

echo "OK:"
ls -lh bin/
