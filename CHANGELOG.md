# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Build the Docker image with Node.js 26 and Go 1.27.5.
- Exclude local credentials, data, and Git history from the Docker build
  context.
- Update pnpm to `12.31.0` and Biome to `2.6.12`.
- Configure Dependabot cooldowns, grouped minor and patch updates, and scoped
  commit messages.
- Fail release publication when `CHANGELOG.md` has no section for the release
  tag.

## [1.2.0] - 2026-12-23

### Added

- Add a GitHub Pages site with a sample Algorand block explorer and a Docker
  quick start.

### Changed

- Require Node.js `24.15.0` or later for the frontend.
- Deploy the GitHub Pages site from `site/` with GitHub Actions.
- Rename the Docker Compose file to `compose.yaml` and update the Docker build
  ignore rules to match.

## [1.1.0] - 2026-12-19

### Security

- **Before upgrading**, set the matching URL explicitly for every primary
  and fallback provider token, even when using a default provider. Bussola
  now rejects token-only settings at startup to prevent sending credentials
  to an unintended endpoint. See the [configuration guide](README.md#configuration).

### Added

- Compact dashboard events now include existing application and asset IDs
  so live activity links to the same resources as transaction details.
- Added browser accessibility and visual regression checks for both themes,
  plus container image vulnerability scanning in CI.

### Changed

- Bussola now validates configured ABI signatures at startup. Invalid
  configuration prevents the service from starting.
- Resource lookups and dashboard refreshes now share a process-wide limit.
  When capacity stays unavailable for 200 ms, requests return HTTP 503 with
  a `Retry-After` header.
- Reduced memory allocations when decoding large blocks. Compose defaults
  to a 350 MiB Go memory target within the 512 MiB container limit.
- The runtime image no longer includes a shell. Use `/bussola healthcheck`
  to check the service inside the container.
- Improved transaction summaries, ABI results and keyboard navigation.
  The inspector now renders nested fields when expanded.

### Fixed

- Atomic group lookups now follow bounded pagination, reject repeated
  cursors and mismatched transactions, and cache only complete, nonempty groups.
- Incomplete block header windows no longer replace complete dashboard snapshots.
- Equivalent numeric block identifiers now share a cache entry.
- Failed account page requests preserve the current results and filters.

## [1.0.0] - 2026-12-18

### Added

- First implementation of Bussola.
