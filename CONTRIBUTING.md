# Contributing to Bussola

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

- Go 1.26.4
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
- `go vet` with the test overlay
- Go tests with `-race` and coverage written to `.cache/tests.out`

New Go test files must be placed in `tests/` and registered in
[tests/overlay.json](tests/overlay.json) so the runner includes them. Running
`go test ./...` directly in `backend/` skips the overlay tests.

To run a focused Go test, pass arguments to the runner, for example
`./tests/run.sh -run TestAPIValidation`. Arguments are forwarded to `go test`,
so this skips the default Node tests, `go vet`, and race flags.

For frontend formatting and linting, use Biome with the existing configuration
in [frontend/biome.json](frontend/biome.json):

```sh
cd frontend
pnpm exec biome check .
```

**Build note:** `pnpm build` currently fails its TypeScript check with TS2882
for the CSS import in `src/main.tsx`. Until that
is fixed, verify the production frontend build with:

```sh
cd frontend
pnpm check:api
pnpm exec tsc --noEmit --types vite/client
pnpm exec vite build
```

## Code style

- Follow existing patterns and package boundaries.
- Format Go code with `gofmt` and keep `go vet` clean.
- Keep frontend code formatted with Biome and written in TypeScript.
- Keep user-facing text, comments, and documentation clear and concise.
- Add tests for bug fixes and new behavior where practical.

## Submitting a pull request

Describe what changed, why, how you tested it, and any related issue. Make sure
the tests and relevant checks pass before requesting review, and respond to
review feedback. Maintainers will review and may request changes before
merging.