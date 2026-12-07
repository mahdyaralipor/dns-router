#!/usr/bin/env bash
# Build the Windows installer (.exe); requires NSIS (makensis).
set -euo pipefail
cd "$(dirname "$0")"

ver="${1:-}"
if [ -z "$ver" ]; then
  echo "usage: ./build-windows-installer.sh <version>   e.g. ./build-windows-installer.sh 1.0.15" >&2
  exit 2
fi
ver="${ver#v}"

if ! command -v makensis >/dev/null 2>&1; then
  echo "makensis not found — install NSIS (Linux: sudo apt install nsis)" >&2
  exit 2
fi

echo "-> windows/amd64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/dnsrouter.exe ./cmd/dnsrouter

echo "-> windows/amd64 desktop"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o bin/dnsrouter-app.exe ./cmd/dnsrouter-app

echo "-> test"
go test ./...

echo "-> installer"
makensis -INPUTCHARSET UTF8 -V2 \
  -DVERSION="$ver" \
  -DAPPEXE="$PWD/bin/dnsrouter.exe" \
  -DAPPUIEXE="$PWD/bin/dnsrouter-app.exe" \
  -DOUTFILE="$PWD/bin/dnsrouter_${ver}_setup.exe" \
  -DICONFILE="$PWD/deploy/dnsrouter.ico" \
  deploy/dnsrouter.nsi

echo "OK: bin/dnsrouter_${ver}_setup.exe"
