#!/usr/bin/env sh
# Builds dist/ReachportDesk.exe and dist/ReachportDesk-Windows.zip (the single download).
# Needs Go and zip. Works on Linux, macOS and Windows (Git Bash).
set -e
cd "$(dirname "$0")/.."
V="${1:-dev}"
rm -rf dist && mkdir -p dist/pkg
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$V" -o dist/ReachportDesk.exe ./cmd/reachport-desk
cp dist/ReachportDesk.exe package/* dist/pkg/
(cd dist/pkg && zip -q -r ../ReachportDesk-Windows.zip .)
rm -rf dist/pkg
(cd dist && sha256sum ReachportDesk.exe ReachportDesk-Windows.zip > SHA256SUMS.txt)
cat dist/SHA256SUMS.txt
