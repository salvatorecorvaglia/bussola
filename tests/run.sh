#!/bin/sh
set -eu
cd "$(dirname "$0")/../backend"
mkdir -p ../.cache
export GOCACHE="$PWD/../.cache/go-build"
overlay=$(mktemp "$PWD/../.cache/overlay.XXXXXXXX")
trap 'rm -f "$overlay"' EXIT
node ../tests/go-overlay.mjs > "$overlay"
if [ "$#" -eq 0 ]; then
    node --test ../tests/*.test.mjs
    go vet -overlay="$overlay" ./...
    set -- -count=1 -race -coverprofile=../.cache/tests.out
fi
go test -overlay="$overlay" -coverpkg=./... "$@" .
