#!/bin/sh
# Project rules a compiler cannot check. An optional argument is a commit range
# whose messages are checked too.
set -eu
cd "$(dirname "$0")/.."
status=0
fail() { echo "policy: $1" >&2; status=1; }

if grep -Eq '^(require|replace)' go.mod; then
	fail "go.mod adds a dependency; agree it in an issue first"
fi
# Go links .syso files straight into the program, and nobody can review a binary.
binaries=$(git ls-files '*.syso' '*.exe' '*.dll' '*.so' '*.dylib' '*.a' '*.o')
[ -z "$binaries" ] || fail "binary files are not allowed: $binaries"

if [ -n "${1:-}" ]; then
	dashes=$(printf '\342\200\223|\342\200\224')
	if git log --format=%B "$1" | LC_ALL=C grep -Eq "$dashes"; then
		fail "commit messages must not contain en or em dashes"
	fi
fi
exit $status
