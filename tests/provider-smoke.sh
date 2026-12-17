#!/bin/sh
# Optional read-only check against an explicitly selected running deployment.
set -eu
base=${1:?Supply the deployment base URL}
network=${2:-mainnet}
case "$network" in mainnet|testnet) ;; *) exit 2 ;; esac
for path in ready dashboard blocks/7; do
  curl -fsS --max-time 20 -o /dev/null -w "$path HTTP %{http_code}\n" "${base%/}/api/v1/$path?network=$network"
done
