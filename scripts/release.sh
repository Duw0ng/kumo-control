#!/usr/bin/env bash
# Builds every file of a version into a folder, with its manifest.
#   scripts/release.sh FOLDER
# The same code gives the same files in any computer with these versions of Go
# and Node: the maintainer compares two builds before signing (docs/releases.md).
set -euo pipefail
cd "$(dirname "$0")/.."
GO_VERSION=go1.27.5
NODE_VERSION=v22.24.0
[ "$(go env GOVERSION)" = "$GO_VERSION" ] || { echo "use $GO_VERSION, not $(go env GOVERSION)" >&2; exit 1; }
[ "$(node --version)" = "$NODE_VERSION" ] || { echo "use Node $NODE_VERSION, not $(node --version)" >&2; exit 1; }
out=$(mkdir -p "$1" && cd "$1" && pwd)
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/model/version.go)
[ -n "$version" ]
grep -q "\"version\": \"$version\"" web/package.json || { echo "web/package.json has another version" >&2; exit 1; }
grep -q "KUMO_VERSION = '$version'" desktop/iniciar.mjs || { echo "desktop/iniciar.mjs has another version" >&2; exit 1; }
[ -z "$(ls -A "$out")" ] || { echo "$out is not empty" >&2; exit 1; }
# Which code this is. Without a clean copy of the repository and a clean
# installation of the packages there is no commit, and the signer refuses it.
commit=
if [ -z "${KUMO_KEEP_MODULES:-}" ] && [ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$(pwd -P)" ] && [ -z "$(git status --porcelain)" ]; then
  commit=$(git rev-parse HEAD)
else
  echo "only for tests: it says no commit and cannot be signed" >&2
fi
rm -rf web/dist
(cd web && { [ -n "${KUMO_KEEP_MODULES:-}" ] || npm ci --no-audit --no-fund; } && npm run build) >&2

export CGO_ENABLED=0 GOFLAGS=-mod=readonly GOAMD64=v1 GOARM64=v8.0 GOEXPERIMENT=
build() { GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$out/$3" ./cmd/kumo; }
build linux amd64 kumo-linux-amd64
build linux arm64 kumo-linux-arm64
build windows amd64 kumo-windows-amd64.exe
go run ./scripts/pack tar "$out/kumo-web.tar.gz" web/dist
cp desktop/iniciar.mjs "$out/iniciar.mjs"

# For whoever installs it the first time in Windows.
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
local="$tmp/Kumo Control/local"
mkdir -p "$local/servidor-$version"
cp desktop/iniciar.mjs "$local/"
sed 's/\r*$/\r/' "desktop/Iniciar Kumo.bat" >"$local/Iniciar Kumo.bat"
cp "$out/kumo-windows-amd64.exe" "$local/kumo-$version.exe"
cp "$out/kumo-linux-amd64" "$out/kumo-linux-arm64" "$local/servidor-$version/"
cp -r web/dist "$local/web-$version"
cp LICENSE NOTICE README.md README.es.md README.ja.md "$tmp/Kumo Control/"
go run ./scripts/pack zip "$out/Kumo-Control-windows.zip" "$tmp"
go run ./cmd/kumo release-manifest "$out" "$version" CHANGELOG.md "$commit"
echo "version=$version"
echo "fingerprint=$(sha256sum "$out/manifest.json" | cut -d' ' -f1)"
