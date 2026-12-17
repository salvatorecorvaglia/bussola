#!/bin/sh
set -eu
cd "$(dirname "$0")/../backend"
export GOCACHE="$PWD/../.cache/go-build"
if [ "$#" -eq 0 ]; then
    node --test ../tests/*.test.mjs
    go vet -overlay=../tests/overlay.json ./...
    set -- -race -coverprofile=../.cache/tests.out
fi
exec go test -overlay=../tests/overlay.json -coverpkg=./... "$@" .
