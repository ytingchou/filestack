#!/usr/bin/env bash
# Cross-compile FileStack.exe for Windows 11 x86-64 from Linux/macOS.
set -euo pipefail
cd "$(dirname "$0")"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go vet ./...
mkdir -p dist
go build -trimpath -ldflags="-H windowsgui -s -w" -o dist/FileStack.exe .
file dist/FileStack.exe || true
ls -lh dist/FileStack.exe
sha256sum dist/FileStack.exe || shasum -a 256 dist/FileStack.exe
