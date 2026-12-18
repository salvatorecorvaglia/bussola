<p align="center">
  <img src="resources/bussola.svg" alt="Bussola logo" width="96" height="96">
</p>

<p align="center">
  <a href="https://github.com/salvatorecorvaglia/bussola/releases/latest"><img src="https://img.shields.io/github/v/release/salvatorecorvaglia/bussola?label=release&style=flat-square&labelColor=14161b&color=397dbf" alt="Release"></a>
  <a href="https://github.com/salvatorecorvaglia/bussola/releases"><img src="https://img.shields.io/github/downloads/salvatorecorvaglia/bussola/total?label=downloads&style=flat-square&labelColor=14161b&color=449160" alt="Downloads"></a>
  <a href="https://github.com/salvatorecorvaglia/bussola"><img src="https://img.shields.io/github/stars/salvatorecorvaglia/bussola?label=stars&logo=github&logoColor=white&style=flat-square&labelColor=14161b&color=af7928" alt="Stars"></a>
  <a href="https://github.com/salvatorecorvaglia/bussola/commits/main"><img src="https://img.shields.io/github/last-commit/salvatorecorvaglia/bussola?label=last%20commit&style=flat-square&labelColor=14161b&color=c3437b" alt="Last commit"></a>
  <a href="https://github.com/salvatorecorvaglia/bussola/blob/main/LICENSE"><img src="https://img.shields.io/github/license/salvatorecorvaglia/bussola?label=license&style=flat-square&labelColor=14161b&color=6850d8" alt="License"></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26.12-397dbf?style=flat-square&labelColor=14161b&logo=go&logoColor=white" alt="Go 1.26.12">
  <img src="https://img.shields.io/badge/Algorand-MainNet%20%7C%20TestNet-c3437b?style=flat-square&labelColor=14161b" alt="Algorand MainNet | TestNet">
  <img src="https://img.shields.io/badge/Docker-Compose-af7928?style=flat-square&labelColor=14161b&logo=docker&logoColor=white" alt="Docker Compose">
  <img src="https://img.shields.io/badge/built%20with-React%20%C2%B7%20TypeScript%20%C2%B7%20Vite-6850d8?style=flat-square&labelColor=14161b" alt="Built with React · TypeScript · Vite">
</p>

# Bussola 🧭

Bussola is a self-hosted block explorer for Algorand MainNet and TestNet.
Follow live chain activity, inspect transactions and atomic groups, or explore
an account’s holdings, transaction history, and created assets and applications.

The Go server serves the React frontend and a versioned HTTP API. By default,
it reads ledger data from Nodely’s public Algod and Indexer endpoints and
resolves `.algo` names through NFD. You need internet access to those services,
but you can run Bussola without a local node or database.

## Quick start with Docker Compose

From the repository root, run:

```sh
docker compose up --build
```

Open [Bussola on localhost:8080](http://localhost:8080). Both networks are
enabled by default. Select a network and open a recent block from the activity
feed. Follow a transaction to inspect its fields and raw data.

Press **Ctrl+K** or **⌘K** to search by address, transaction ID, or `.algo`
name. For a number, choose **block**, **asset**, or **app** to specify what
the number identifies.

## Configuration

Compose reads an optional `.env` file in the repository root. To run only
TestNet, for example, add this line to `.env` and rerun `docker compose up`:

```dotenv
ENABLED_NETWORKS=testnet
```

See [.env.example](.env.example) for defaults and additional settings.

| Setting | Purpose |
| --- | --- |
| `BIND_ADDRESS` | Host address for Compose port 8080. Defaults to `127.0.0.1`. |
| `LISTEN` | Go server listen address. Keep `:8080` with the supplied Compose port mapping. |
| `MAINNET_ALGOD_URL`, `MAINNET_INDEXER_URL` | Override the MainNet providers. Use the `TESTNET_` prefix for TestNet. |
| `PROVIDER_CONCURRENCY` | Limit concurrent requests to providers. |
| `API_RPS`, `SSE_PER_PEER` | Limit requests per second and simultaneous event streams per peer. |

For an authenticated provider, pair its URL with the corresponding token,
such as `MAINNET_ALGOD_TOKEN`. To add a backup, set
`MAINNET_ALGOD_FALLBACK_URL` and, if needed, `MAINNET_ALGOD_FALLBACK_TOKEN`.
Keep tokens out of version control.

## Check a running instance

```sh
curl -fsS http://localhost:8080/api/v1/health
curl -fsS 'http://localhost:8080/api/v1/ready?network=testnet'
```

The first request checks the server. The second checks the selected network’s
Algod and Indexer. If readiness returns HTTP 503, check provider connectivity,
node catch-up status, and Indexer availability and lag.

The [OpenAPI contract](backend/internal/api/openapi.json) documents the
ledger endpoints, ABI decoding, and live dashboard stream.

## Local development

Use Go 1.26.12, Node.js 24, and pnpm 12.23.0. Start each terminal in the
repository root. In the first, run the API:

```sh
cd backend
go run .
```

In the second, start the frontend:

```sh
cd frontend
pnpm install --frozen-lockfile
pnpm dev
```

Open the URL Vite prints, usually [localhost:5173](http://localhost:5173).
Vite proxies `/api` to port 8080. When running Go directly, export configuration
variables in the shell before starting the server.

Run all suites from the repository root.

```sh
./tests/verify.sh
```

Use the test runner to include Go tests under `tests/`. Running
`go test ./...` inside `backend/` skips them.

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
