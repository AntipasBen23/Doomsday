#!/bin/sh
# Builds the release archive in dist/. Run it on Linux or macOS so that the
# zip keeps the execute bit for the Mac programs.
set -eu

version=${1:?usage: scripts/release.sh VERSION}
name="doomsday-$version"
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p "dist/$name"

build() {
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags="-s -w" -o "dist/$name/$3" .
}
build windows amd64 doomsday-windows.exe
build darwin arm64 doomsday-mac
build darwin amd64 doomsday-mac-intel

cp LICENSE START-HERE.txt "dist/$name/"

# Each program must stay under 10 MB so it can be passed around by Bluetooth.
for f in "dist/$name"/doomsday-*; do
	size=$(wc -c <"$f")
	echo "$f: $size bytes"
	[ "$size" -lt 10485760 ] || { echo "$f is too large" >&2; exit 1; }
done

(cd "dist/$name" && sha256sum doomsday-* LICENSE START-HERE.txt >SHA256SUMS.txt)
(cd dist && zip -qr "$name.zip" "$name" && sha256sum "$name.zip" "$name"/doomsday-* >SHA256SUMS.txt)
