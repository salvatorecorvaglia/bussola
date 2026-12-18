#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
backend_checks() {
  files=$(gofmt -l backend tests/*.go)
  if [ -n "$files" ]; then printf 'Needs gofmt\n%s\n' "$files"; exit 1; fi
  ./tests/run.sh
  (cd backend && PATH="$PATH:$(go env GOPATH)/bin" govulncheck ./...)
}
frontend_checks() (
  cd frontend
  pnpm exec biome check .
  pnpm check:api
  pnpm test:coverage
  pnpm build
  pnpm test:browser --browser all
  pnpm audit
)
contract_checks() (
  cd frontend
  pnpm check:api
  pnpm test:contract
)
container_checks() {
  docker compose config --quiet
  docker build -t bussola:local-audit .
  ./tests/container.sh
}
case "${1:-all}" in
  backend) backend_checks ;;
  frontend) frontend_checks ;;
  contract) contract_checks ;;
  container) container_checks ;;
  all)
    backend_checks
    frontend_checks
    contract_checks
    container_checks
    ;;
  *) echo 'Usage: tests/verify.sh [backend|frontend|contract|container]' >&2; exit 2 ;;
esac
