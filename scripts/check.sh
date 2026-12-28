#!/bin/sh
# Every change must pass this. CI runs the same script, so a pass here means a
# pass there, apart from the race detector and platform differences.
set -eu
cd "$(dirname "$0")/.."

echo "format"
unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "run gofmt -w on:" >&2; echo "$unformatted" >&2; exit 1; }

echo "vet"
go vet ./...

echo "staticcheck"
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...

echo "policy"
sh scripts/policy.sh

echo "test"
go test ${RACE:+-race} ./...
