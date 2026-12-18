# Contributing to Bussola 🧭

Thanks for helping improve Bussola! Bug reports, documentation fixes, tests,
and code changes are all welcome.

## Before you start

- Search existing [issues](https://github.com/salvatorecorvaglia/bussola/issues)
  before opening a new one.
- For large or behavior-changing work, open an issue first to discuss the
  approach.
- Please be respectful and constructive in issues, reviews, and discussions.
- Do not report security vulnerabilities in a public issue.

## Requirements

- Go 1.26.12
- Node.js 24
- pnpm 12.23.0

## Local setup

Fork and clone the repository, then install the frontend dependencies:

```sh
git clone https://github.com/<your-username>/bussola.git
cd bussola/frontend
pnpm install --frozen-lockfile
```

Start the Go API from one terminal:

```sh
cd backend
ENABLED_NETWORKS=mainnet,testnet go run .
```

Start the frontend from another terminal:

```sh
cd frontend
pnpm dev
```

Open the URL Vite prints, usually [localhost:5173](http://localhost:5173).
Requests under `/api` are proxied to `http://localhost:8080`; update
[frontend/vite.config.ts](frontend/vite.config.ts) if you change the backend
port.

Use [.env.example](.env.example) as a reference and never commit
`.env` files, tokens, or other secrets.

## Making changes

1. Create a branch from `main`.
2. Keep each pull request focused on one logical change.
3. Update documentation when behavior or configuration changes.
4. Add notable user-facing changes under `Unreleased`.
5. Avoid committing generated or build output such as `node_modules/`,
   `frontend/dist/`, `backend/web/assets/`, or `.cache/`.

### API contract changes

The OpenAPI file at
[backend/internal/api/openapi.json](backend/internal/api/openapi.json) is the
source of truth for the API.

1. Edit the OpenAPI contract first.
2. From `frontend/`, run `pnpm gen:api` to regenerate
   `frontend/src/api/generated.ts`.
3. Do not edit `generated.ts` by hand.
4. Run `pnpm check:api` to confirm the generated client is up to date.

## Tests and checks

Run the test suite and API client check from the project root:

```sh
./tests/run.sh
(cd frontend && pnpm check:api)
```

`tests/run.sh` runs:

- Node tests matching `tests/*.test.mjs`
- `go vet`
- Go tests with `-race` and coverage written to `.cache/tests.out`

Package tests live beside their Go sources under `backend/`. The integration
fixtures, runtime contract and load benchmarks live in `tests/`. Use
`./tests/run.sh` from the repository root to exercise both sets.
It discovers `tests/*_test.go` and creates a temporary Go overlay so tests can
access the backend package. Plain `go test ./...` in `backend/` skips the overlay tests.
The last line of the default runner reports combined statement coverage across
packages. The individual package percentages only cover that test binary.
Use `(cd backend && go test ./internal/gateway -fuzz=FuzzDecode -fuzztime=15s)`
to compare pooled decoding against a fresh standard JSON decoder.

Frontend unit, browser and contract suites live in `tests/frontend/` and use
the dependencies installed in `frontend/`.

To run a focused Go test, pass arguments to the runner, for example
`./tests/run.sh -run TestAPIValidation`. Arguments are forwarded to `go test`,
so this skips the default Node tests, `go vet`, and race flags.

For frontend formatting and linting, use Biome with the existing configuration
in [frontend/biome.json](frontend/biome.json):

```sh
cd frontend
pnpm exec biome check .
(cd ../tests && ../frontend/node_modules/.bin/biome check frontend go-overlay.mjs)
```

```sh
cd frontend
pnpm check:api
pnpm build
```

## Visual references

Chromium compares the dashboard against macOS and Linux reference images
for both themes at 320, 360, 768 and 1280 pixels. Tests fix the clock, wait
for the bundled fonts and allow at most 0.1% differing pixels. All three
engines also check theme restoration, accessibility and overflow.

After an intentional visual change, review the Playwright diff. Regenerate
the affected references on macOS and Linux with the locked Playwright version.
Run these commands from `frontend/` and inspect the resulting PNGs under
`tests/frontend/browser/accessibility.spec.ts-snapshots/` before including them
in a change.

```sh
pnpm build
pnpm test:browser --browser chromium -g 'theme round trip' --update-snapshots
pnpm test:browser --browser chromium -g 'theme round trip'
```

## Release checks

Run the following from the repository root with Docker running.

```sh
./tests/run.sh -race -count=3
(cd backend && govulncheck ./...)
(cd frontend && pnpm build && pnpm test && pnpm test:contract && pnpm audit --audit-level high)
(cd frontend && pnpm exec playwright install && pnpm test:browser --browser=all)
docker build --no-cache -t bussola:local-audit .
./tests/container.sh
```

The smoke test starts a provider fixture and Nginx on an isolated
Docker network, checks health, readiness, dashboard, SPA fallback, immutable
assets and two consecutive frames from both SSE views, then stops the service. To check a running deployment against
its configured upstreams separately, run
`./tests/provider-smoke.sh http://localhost:8080 testnet`.

For base image updates, review the candidate release and inspect the multi-platform
digest with `docker buildx imagetools inspect IMAGE:TAG`. Replace the matching
Dockerfile tag and digest together. Update the Nginx pin in `tests/container.sh` the same way. Keep the Go version aligned with
`backend/go.mod` and rerun the release checks.

### Performance and coverage

```sh
./tests/run.sh
(cd backend && go tool cover -func=../.cache/tests.out)
./tests/run.sh -run '^$' -bench . -benchmem
BUSSOLA_LOAD=1 ./tests/run.sh -count=1 -v -run TestColdRetention
BUSSOLA_LOAD=long ./tests/run.sh -count=1 -v -run TestSustainedLoad -o ../.cache/load.test -memprofile=../.cache/heap.out
(cd backend && go tool pprof -top ../.cache/load.test ../.cache/heap.out)
```

The retention check fills 32 MiB with short-lived entries, then checks that
traffic on a different key releases the expired data. The load test reports
p50, p95 and p99 request latency, heap and goroutine counts over 60 five-second
cycles (24 with `BUSSOLA_LOAD=1`)
of eight concurrent readers rotating through 4,096 block identifiers. Compare
post-GC samples after warm-up. The test uses an in-memory provider.
Use `BenchmarkDashboardRounds` to separate cold, warm and advancing rounds.
`BenchmarkConcurrentBlocks` exercises distinct 1,500-transaction blocks
through the HTTP handler. The base case repeats a self-transfer address.
`BenchmarkConcurrentBlocksDistinct` uses unique sender and receiver addresses
to exercise checksum validation on every payment.
Compare successful blocks per second alongside
allocations so overload responses cannot inflate throughput.

```sh
GOMEMLIMIT=350MiB ./tests/run.sh -run '^$' -bench 'ConcurrentBlocks|DashboardRounds' -cpu=2 -count=3 -benchmem -o ../.cache/profile.test -cpuprofile=../.cache/cpu -memprofile=../.cache/mem
(cd backend && go tool pprof -top -alloc_space ../.cache/profile.test ../.cache/mem)
grype docker:bussola:local-audit --fail-on high
```

## Frontend organization

Keep route selection and preference handling in `frontend/src/app/`. Place
dashboard, account, search and inspector behavior in `features/`, shared ledger
components in `components/ledger/` and generic controls in `components/ui/`.
Styles are loaded through `styles/index.css` in token, base and component order.
The browser suite runs axe checks at 360 and 1280 pixels on dashboard, account
and block fixtures. Manual assistive-technology checks are still useful.

## Code style

- Follow existing patterns and package boundaries.
- Format Go code with `gofmt` and keep `go vet` clean.
- Keep frontend code formatted with Biome and written in TypeScript.
- Keep user-facing text, comments, and documentation clear and concise.
- Add tests for bug fixes and new behavior where practical.

## 📬 Submitting Pull Requests

1. **Create a topic branch**:
   ```bash
   git checkout -b feature/awesome-feature
   ```
2. **Commit your changes**:
   Keep commits atomic and write clear, descriptive commit messages.
3. **Push to your fork**:
   ```bash
   git push origin feature/awesome-feature
   ```
4. **Open a Pull Request**:
   - Provide a clear title and description explaining the motivation and changes made.
   - Link related issues (e.g. `Fixes #123`).

---

Happy coding! 🧭