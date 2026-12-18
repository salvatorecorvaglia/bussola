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

# Bussola

**Self-hosted block explorer for Algorand**

**Bussola** is a self-hosted block explorer for Algorand MainNet and TestNet. Follow live chain activity, inspect transactions and atomic groups, or explore an account’s holdings, transaction history, and created assets and applications.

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
**Before upgrading**, set the matching explicit URL for every token, even
when using a default provider. Startup rejects token-only settings. Remote
credentials require HTTPS. Keep tokens out of version control.

Give each Algod and Indexer backup its own credentials. Bussola reserves
time for the backup when a primary times out, returns invalid data, fails
or rate limits requests. A missing record, bad request or authentication
error ends the lookup. Neither endpoint shares tokens with the other.

The runtime image contains the static server and CA bundle. It has no shell
or package manager. Use `docker compose exec bussola /bussola healthcheck`
to probe the default listener from inside the container.

### Operating limits

Compose defaults to a 512 MiB container and a 350 MiB Go memory target.
Adjust `MEMORY_LIMIT` and `GOMEMLIMIT` together, leaving room for runtime
overhead and bursts. The Go target is soft. Four resource lookups or
dashboard refreshes can run concurrently across networks. If a slot stays
unavailable for 200 ms, HTTP clients receive 503 with `Retry-After`.
`PROVIDER_CONCURRENCY` separately limits work at each provider URL.

By default, rate and stream limits use the direct peer. Set
`TRUSTED_PROXIES` to comma-separated CIDRs only for reverse proxies that
overwrite `X-Real-IP` with the verified client address. Restrict direct
access to the service when running behind a proxy.

### Optional ABI signatures

Create `abi.json` with network names, decimal application IDs and supported
ARC-4 signatures, for example `{"mainnet":{"42":["read(uint64)void"]}}`.
Add the following to `compose.override.yaml` alongside the Compose file,
or merge it into your existing override. Ensure UID 65532 can read the file.

```yaml
services:
  bussola:
    environment:
      ABI_FILE: /etc/bussola/abi.json
    volumes:
      - ./abi.json:/etc/bussola/abi.json:ro
```

Restart the service after changes. Invalid networks, application keys,
empty method lists and unsupported signatures prevent startup.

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
