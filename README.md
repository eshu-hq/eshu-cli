# eshu-cli

> **New to Eshu?** Start at [eshu-hq/eshu](https://github.com/eshu-hq/eshu) ([Start Here](https://github.com/eshu-hq/eshu/blob/main/docs/public/start-here.md) · [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md) · [Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md)).

`eshu-cli` (`v0.2.3+`) is the standalone user CLI for Eshu, a self-hosted
context graph linking code, dependencies, infrastructure, and runtime systems.
Query commands call the Eshu HTTP API (`ESHU_SERVICE_URL`, default
`http://localhost:8080`) and print structured JSON or terminal tables. This
repository owns the CLI commands and HTTP API clients; storing the graph and
running the server stay in Eshu core.

## Command ownership

Every active user-facing command family runs directly in `eshu-cli`:

- **Query and analysis (HTTP only):** `list` (`ls`), `index-status`, `query`,
  `find`, `analyze`, `trace`, `map`, `freshness`, `playbooks`, and `ecosystem`.
- **Query and analysis (HTTP with optional local inspection):** `stats` (checks
  local path selectors with `os.Stat`/`filepath.Abs` before querying over HTTP)
  and `change` (`change impact` and `change plan` run local `git diff` via
  `--repo-path` when `--base` or `--head` is passed without `--file`).
- **Reports and scorecards (offline rendering, local JSON I/O, and HTTP):**
  `report` (root verb renders an operator digest offline with optional
  `--artifact-out`; `report capture` queries over HTTP and writes optional
  `--out`; `report validate` reads JSON from `--from` or stdin before posting
  over HTTP), `service-report` (reads JSON from `--from` and optional
  `--supply-chain-from` or stdin before posting over HTTP), and
  `answer-quality-scorecard` (reads JSON from `--from` or stdin before posting
  over HTTP).
- **Configuration, setup, and diagnostics:** `config`, `mcp setup` (`m`),
  `mcp tools`, `neo4j` (`n`), `doctor`, `workspace`, `component`, `completion`,
  `help`, and `version`.
- **Operational and verification workflows:** `index` (`i`), `scan`,
  `vuln-scan`, `docs`, `demo`, `demo-benchmark`, `first-run`,
  `first-run-benchmark`, `hosted-setup`, `hosted-onboard`, `assistant`,
  `investigation`, `evidence`, `competitive-parity`,
  `evidence-packet-dogfood`, `pack`, `collector-pack`, and `registry`.
- **Local SQLite code graph:** `local` (`eshu local {index,dead-code,mcp,hooks}`)
  delegates in pure Go to the `eshu-local` companion binary.

A few commands intentionally live outside `eshu-cli`:

- **Core `eshu` binary ([`eshu-hq/eshu`](https://github.com/eshu-hq/eshu)):**
  owns server launchers and local extension-host runtime commands (`api`,
  `mcp start`, `serve`, and local `component` host verbs).
- **`eshu-admin`:** owns core Postgres repair and operational commands (`admin`
  prints a redirect stub).
- **Retired local-mode stubs (`cmd/eshu/stubs.go`):** `graph`, `watch`, and `w`
  exit with guidance pointing to `eshu local` (SQLite code graph via
  `eshu-local`) or `eshu demo up` (Docker Compose).

```mermaid
flowchart LR
    U[Terminal or script] -->|eshu list, eshu find, ...| C[eshu-cli<br/>this repo]
    C -->|HTTP| A[Eshu API / core]
    A --> G[(Graph and durable stores)]
```

Most query commands talk only over HTTP, except `stats` (checks local path
selectors with `os.Stat`/`filepath.Abs`) and `change` (`change impact` and
`change plan` run local `git diff` via `--repo-path` when `--base` or `--head`
is passed without `--file`). The root `report` verb renders offline even
without `--artifact-out`; `report capture` writes optional `--out`; and
`report validate`, `service-report`, and `answer-quality-scorecard` read JSON
from `--from`/`--supply-chain-from` or from stdin when `--from` is omitted.
Commands that touch local files or sibling binaries (`config set`,
`mcp setup --write`, `assistant install`, `index`, `scan`, `vuln-scan`, `demo`,
`docs verify`, `local`) are enumerated in
[Concepts: boundaries](docs/concepts/boundaries.md).

## When to use this repository

Use `eshu-cli` to query a running Eshu server from a terminal or script,
configure MCP clients with `eshu mcp setup` (`--platform` supports generic,
Cursor, VS Code, Antigravity, and other MCP clients), or run user-facing
verification workflows (`scan`, `vuln-scan`, `docs`, `demo`, `first-run`,
`hosted-setup`, `assistant`, `evidence`, `investigation`).

To run the full server stack, use
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy). For server launchers,
use [eshu-hq/eshu](https://github.com/eshu-hq/eshu).

## Quickstart

### Prerequisites

- **A running Eshu API server** for query commands. Point `ESHU_SERVICE_URL` at
  it (default `http://localhost:8080`). See
  [eshu-deploy](https://github.com/eshu-hq/eshu-deploy) to stand one up.
- **An API token** if your server enforces authentication. Set `ESHU_API_KEY`;
  it is sent as a bearer token only when set. See
  [Auth setup](docs/guides/auth-setup.md).

`eshu version` and `eshu --help` run offline with no server or sibling repo.

### Install

The examples below use `v0.2.3`; substitute any release tag you need.

**Pre-built binary** —
[GitHub Releases](https://github.com/eshu-hq/eshu-cli/releases) publishes all
four targets (**Linux `x86_64`/`arm64`** and **macOS `arm64`/`x86_64`**) with
`SHA256SUMS` (and a `SHA256SUMS.txt` alias). On Windows, build from source with
Go `1.26.12`.

```bash
# macOS arm64 shown; on Linux x86_64 use eshu-linux-x86_64 instead.
mkdir -p ~/bin && cd ~/bin
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/eshu-macos-arm64
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/SHA256SUMS
shasum -a 256 -c --ignore-missing SHA256SUMS   # Linux: sha256sum -c --ignore-missing SHA256SUMS
chmod +x eshu-macos-arm64 && mv eshu-macos-arm64 eshu
./eshu version                                 # Eshu v0.2.3
```

Add `~/bin` to your `PATH` so you can invoke `eshu` directly. See
[Release](docs/release.md) for verifying build provenance attestations with
`gh attestation verify`.

**Container image** from GHCR (`linux/amd64` and `linux/arm64`, distroless,
binary-only with no shell):

```bash
docker run --rm ghcr.io/eshu-hq/eshu-cli:v0.2.3 --help
```

Tags are `vX.Y.Z` for releases, plus `latest` and `main` for the newest `main`
build. Inside a container, `localhost` resolves to the container itself, so pass
a reachable service URL:

```bash
docker run --rm \
  -e ESHU_SERVICE_URL=http://host.docker.internal:8080 \
  -e ESHU_API_KEY \
  ghcr.io/eshu-hq/eshu-cli:v0.2.3 list
```

On Linux, add `--add-host=host.docker.internal:host-gateway`. Release images
stamp the tag into `eshu version`; `main` images stamp the short commit SHA.

**From source** with Go `1.26.12` (see [`go.mod`](go.mod)):

```bash
go build -o /tmp/eshu ./cmd/eshu
/tmp/eshu version
```

### Make your first call

```bash
export ESHU_SERVICE_URL=http://localhost:8080
export ESHU_API_KEY='change-me'
eshu list
```

`eshu version` prints `Eshu <version>` (`dev` for unstamped source builds).
`eshu list` calls `GET /api/v0/repositories` and prints the response JSON. Run
`eshu --help` for the full command tree.

`eshu collector-pack validate <path> [--json]` checks a collector-pack/v1
YAML or JSON file, or a directory of pack files, offline: strict decode,
SSRF host allowlist, secret/env-var rules, fact-kind lookup, and the
canonical `sha256:` digest. `eshu collector-pack test [path] [--fixtures <path>] [--shard k/n] [--list-cells] [--json]`
runs the six-cell cassette conformance suite (`schema-validation`,
`positive-emission`, `negative-suppression`, `redaction-and-secret-safety`,
`determinism`, `pagination-and-bounds`). A file path tests one pack and
discovers companion fixtures; a directory path runs `corpus.yaml`. Both
commands read local files only and never open a network connection.

## Documentation

| Guide | What you will find |
| --- | --- |
| [Documentation index](docs/README.md) | Map of every guide and reference page |
| [Getting started](docs/getting-started/README.md) | Install the binary or image and run your first command |
| [Guides](docs/guides/README.md) | Day-to-day usage, credentials and profiles, and troubleshooting |
| [Concepts](docs/concepts/README.md) | Request flow and HTTP vs. local-disk boundaries |
| [Configuration reference](docs/reference/configuration.md) | Flags, env vars, profiles, saved settings, and exit codes |
| [Telemetry reference](docs/reference/telemetry.md) | Outbound W3C `traceparent`/`tracestate` propagation, stdout/stderr, and credential hygiene |
| [Architecture](docs/architecture/README.md) | Role in the Eshu polyrepo, components, and stack |
| [Diagrams](docs/diagrams/README.md) | Diagrams with captions and text equivalents |
| [Release](docs/release.md) | Versioned binaries, checksums, attestations, and upgrades |

## Related repos

[eshu](https://github.com/eshu-hq/eshu) holds the core engine,
[eshu-api](https://github.com/eshu-hq/eshu-api) serves the HTTP API,
[eshu-mcp](https://github.com/eshu-hq/eshu-mcp) serves the MCP tool catalog, and
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy) runs the full stack.
Start at [Start Here](https://github.com/eshu-hq/eshu/blob/main/docs/public/start-here.md),
read the [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md),
or browse the [Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md).

## Development

`make ci` runs the local equivalents of CI (`lint`, `test`, `race`):

- `make filecap` — enforces the 500-line cap on every `.go` file
- `make lint` — runs `filecap`, `go vet ./...`, `golangci-lint run ./...`, `golangci-lint fmt --diff ./...`, and `go mod tidy` cleanliness
- `make test` — runs `go build ./...` and `go test ./... -count=1` (unit and package tests)
- `make race` — runs `go test ./... -race -count=1` and enforces `COVERAGE_FLOOR` via `scripts/coverage-gate.sh`

Contract and parity checks run alongside CI:

```bash
bash scripts/check-parity.sh
bash scripts/check-census.sh
bash scripts/check-nofork.sh --fetch
bash scripts/check-tier1-parity.sh check </dev/null
```

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) and
[docs/contributing/README.md](docs/contributing/README.md) for local checks and
PR guidelines, and [`docs/contract/`](docs/contract/) for command compatibility
records. Report security issues privately using [SECURITY.md](SECURITY.md).
Licensed under MIT ([LICENSE](LICENSE)); Go source files carry
`SPDX-License-Identifier: MIT`. Never commit credentials or `.env` files.
