#!/usr/bin/env sh
# Builds everything a person downloads:
#   dist/ReachportDesk-Setup-<version>.exe   the installer (this is the download)
#   dist/ReachportDesk-Windows.zip           the program on its own, no install
#   dist/ReachportDesk.exe                   the program itself
#   dist/SHA256SUMS.txt                      checksums for all of the above
#
# Needs Go, zip, and makensis (NSIS). Set MAKENSIS if it is not on PATH.
# Works on Linux, macOS and Windows (Git Bash).
set -e
cd "$(dirname "$0")/.."
V="${1:-dev}"
MAKENSIS="${MAKENSIS:-makensis}"

rm -rf dist && mkdir -p dist/pkg

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -H=windowsgui -X main.version=$V" \
  -o dist/ReachportDesk.exe ./cmd/reachport-desk

# the installer: per-user, Start Menu, Apps & features, WebView2 check
"$MAKENSIS" -V2 -DVERSION="$V" -DEXE=../dist/ReachportDesk.exe package/installer.nsi

# the portable copy: program, notes and a fresh config, nothing to install
cp dist/ReachportDesk.exe package/config.ini package/SETUP.txt dist/pkg/
(cd dist/pkg && zip -q -r ../ReachportDesk-Windows.zip .)
rm -rf dist/pkg

(cd dist && sha256sum "ReachportDesk-Setup-$V.exe" ReachportDesk.exe ReachportDesk-Windows.zip > SHA256SUMS.txt)
cat dist/SHA256SUMS.txt
