#!/bin/sh
set -eu
cd "$(dirname "$0")/../backend"
mkdir -p ../.cache
export GOCACHE="$PWD/../.cache/go-build"
overlay=$(mktemp "$PWD/../.cache/overlay.XXXXXXXX")
trap 'rm -f "$overlay"' EXIT
node ../tests/go-overlay.mjs > "$overlay"
report=false
packages=./...
# Profiles and fuzzing require one test binary. Load benchmarks and fuzz
# entry points remain in the root package.
for arg in "$@"; do
    case "$arg" in
        -coverprofile|-coverprofile=*) ;;
        -o|-o=*|-c|-*profile|-*profile=*|-fuzz|-fuzz=*) packages=. ;;
    esac
done
if [ "$#" -eq 0 ]; then
    report=true
    node --test ../tests/*.test.mjs
    go vet -overlay="$overlay" ./...
    set -- -count=1 -race -coverprofile=../.cache/tests.out
fi
go test -overlay="$overlay" -coverpkg=./... "$@" "$packages"
if [ "$report" = true ]; then
    go tool cover -func=../.cache/tests.out | tail -1
fi
