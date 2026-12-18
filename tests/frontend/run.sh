#!/bin/sh
set -eu
cd "$(dirname "$0")/../../frontend"
# Resolve the same React and test packages as the application.
if [ ! -e ../tests/frontend/node_modules ] && [ ! -L ../tests/frontend/node_modules ]; then
    ln -s ../../frontend/node_modules ../tests/frontend/node_modules
fi
suite=$1
shift
case "$suite" in
    unit)
        tsc --noEmit -p ../tests/frontend/tsconfig.json
        exec vitest run --root .. tests/frontend/unit "$@"
        ;;
    browser)
        exec playwright test --config ../tests/frontend/playwright.config.ts "$@"
        ;;
    contract)
        BUSSOLA_CONTRACT_OUTPUT="$PWD/../.cache/responses.json" ../tests/run.sh -count=1 -run '^TestRuntimeContract$'
        exec node ../tests/frontend/contract.mjs
        ;;
esac
