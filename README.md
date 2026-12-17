# Bussola

Bussola is a read-only Algorand explorer for MainNet and TestNet.
Follow new blocks on the live dashboard, inspect transactions and accounts,
look up assets and applications, and decode ABI calls. The React frontend
queries a Go API that fetches and caches data from Algod and the Indexer.

## Run locally

Start the API with the default public MainNet and TestNet providers.

```sh
cd backend
ENABLED_NETWORKS=mainnet,testnet go run .
```

Start the frontend.

```sh
cd frontend
pnpm install --frozen-lockfile
pnpm dev
```

Open the URL Vite prints, usually [localhost:5173](http://localhost:5173).
Vite forwards requests under `/api` to `http://localhost:8080`. If you change
the backend port, update the proxy in [vite.config.ts](frontend/vite.config.ts).

## Check the API

```sh
curl -fsS http://localhost:8080/api/v1/health
curl -fsS http://localhost:8080/api/v1/networks
curl -fsS 'http://localhost:8080/api/v1/ready?network=testnet'
curl -fsS 'http://localhost:8080/api/v1/blocks/7?network=testnet'
```

The health check confirms the server is running. Readiness checks the selected
network's Algod and Indexer and returns HTTP 503 if either fails its checks.
Network-specific requests default to `mainnet`. Specify `?network=testnet`
to switch networks.

The server exposes the [OpenAPI contract](backend/internal/api/openapi.json)
at `/api/v1/openapi.json`. After editing the contract, run `pnpm gen:api`
in `frontend/` to regenerate the TypeScript definitions.

## Configuration

Use [.env.example](.env.example) as a reference. Docker Compose loads an
optional `.env` in the project root. For `go run`, export the variables in
your shell before starting the server.

| Variable | Default | Purpose |
| --- | --- | --- |
| `ENABLED_NETWORKS` | `mainnet,testnet` | Comma-separated list of networks to serve |
| `LISTEN` | `:8080` | Go server listen address |
| `BIND_ADDRESS` | `127.0.0.1` | Host interface for the Compose port mapping |
| `API_RPS` | `30` | Requests per second per direct peer, per process |
| `PROVIDER_CONCURRENCY` | `8` | Concurrency limit for upstream requests |
| `ABI_FILE` | Unset | Path to a JSON file of ABI signatures accessible to the server |

MainNet and TestNet use Nodely by default. Override individual services with
variables such as `MAINNET_ALGOD_URL` and `MAINNET_ALGOD_TOKEN`. Replace
`MAINNET` with the network name and `ALGOD` with `INDEXER` or `NFD` as needed.
Algod and Indexer also support secondary providers, for example
`TESTNET_INDEXER_FALLBACK_URL` and `TESTNET_INDEXER_FALLBACK_TOKEN`.

## Production build and Docker

**Known build issue.** The current `pnpm build` type check reports TS2882
for the CSS import in `src/main.tsx`. The Dockerfile runs the same check.
To build the frontend locally without editing the source, supply Vite's
type declarations explicitly.

```sh
cd frontend
pnpm check:api
pnpm exec tsc --noEmit --types vite/client
pnpm exec vite build
```

This produces `frontend/dist/`. The Dockerfile copies that bundle into
`backend/web/` before compiling the Go binary. To enable the standard build,
add `/// <reference types="vite/client" />` to `frontend/src/vite-env.d.ts`.
Then run the following from the project root with Docker Compose.

```sh
docker compose up --build
```

Open [localhost:8080](http://localhost:8080).

## Tests

```sh
./tests/run.sh
(cd frontend && pnpm check:api)
```

The runner executes Node tests, Go vet, and Go tests with race detection.
It writes coverage to `.cache/tests.out`. Register new Go tests in
[tests/overlay.json](tests/overlay.json) so the runner includes them.
Running `go test ./...` directly in `backend/` skips the overlay tests.
See [the testing audit](TESTING-AUDIT.md) for coverage gaps and regression cases.

---

## Contributing 🤝

Contributions are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## Changelog 📜

Detailed release history and version changes can be found in [CHANGELOG.md](CHANGELOG.md).

## Security 🔐

If you discover a security vulnerability, please see our [Security Policy](SECURITY.md).

## License 📝

Distributed under the MIT License. See [LICENSE](LICENSE) for more information.

## Author ✍️

[Salvatore Corvaglia](https://github.com/salvatorecorvaglia)
