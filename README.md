# eshu-cli

> **New to Eshu?** Start at [eshu-hq/eshu](https://github.com/eshu-hq/eshu) ([Start Here](https://github.com/eshu-hq/eshu/blob/main/docs/public/start-here.md) · [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md) · [Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md)).

Status: pre-release. You can build and run the standalone `eshu` CLI today.

`eshu-cli` is the standalone remote/API terminal client for Eshu, a
**self-hosted context graph** linking your code, dependencies, infrastructure,
and runtime systems into a queryable graph. You run a command, `eshu-cli` calls
the Eshu HTTP API (`ESHU_SERVICE_URL`, default `http://localhost:8080`), and it
prints JSON you can read or pipe into other tools. This repo holds the CLI
commands and their API clients. It does not store the graph or run the server;
that work stays in Eshu core.

### Command ownership

The core-to-CLI extraction is mostly complete; the remaining 11 deferred
EXTRACT stubbed commands are tracked in
[`eshu-hq/eshu#13290`](https://github.com/eshu-hq/eshu/issues/13290):

- **`eshu-cli` (this repo):** ships remote/API user commands (`list`, `stats`,
  `index-status`, `config`, `mcp setup`, `query`, `find`, `analyze`, `change`,
  `trace`, `map`, `freshness`, `demo`, `demo-benchmark`, `vuln-scan`, etc.,
  defaulting `ESHU_SERVICE_URL=http://localhost:8080`) plus `component`,
  `help`, `index`, `install`, and `version` alongside core.
- **Core `eshu` binary ([`eshu-hq/eshu`](https://github.com/eshu-hq/eshu)):**
  owns `admin`, `api`, `graph`, `mcp start`, `serve`, `w`, and `watch` (and
  also ships `component`, `help`, `index`, `install`, and `version`).
- **Stubbed commands (`cmd/eshu/stubs.go`):** 15 stub entries total — 4
  redirect to core `main` (`admin`, `graph`, `w`, `watch`), and 11 deferred
  EXTRACT families currently live only in pinned core pre-release
  `v0.0.3-pre-release-21` pending
  [`eshu-hq/eshu#13290`](https://github.com/eshu-hq/eshu/issues/13290)
  (`docs`, `scan`, `first-run`, `first-run-benchmark`, `hosted-setup`,
  `hosted-onboard`, `assistant`, `investigation`, `evidence`,
  `competitive-parity`, `evidence-packet-dogfood`).
- **Known `eshu mcp setup` gaps:** `eshu mcp setup --hosted` URL/port handling
  and `--platform antigravity` support are tracked in
  [`eshu-hq/eshu#13284`](https://github.com/eshu-hq/eshu/issues/13284).

```mermaid
flowchart LR
    U[You in a terminal] -->|eshu list, eshu find, ...| C[eshu-cli<br/>this repo]
    C -->|HTTP| A[Eshu API / core]
    A --> G[(Graph and durable stores)]
```

Put simply: your keystrokes become an HTTP call, and the reply becomes
output on your screen. Query commands only ever talk over HTTP. A few
local/setup-flavored commands (`config set`, `mcp setup --write`, `install`,
`index`, `demo`, `component`) also work on local files and binaries, while
core-only runtime and server commands (`admin`, `api`, `graph`, `mcp start`,
`serve`, `w`, `watch`) stay exclusively in the core `eshu` binary;
[Concepts: boundaries](docs/concepts/boundaries.md) draws that line.

## Is this the repo you want?

Use it to query a running Eshu server from a terminal or script, to wire an AI
editor up to Eshu with `eshu mcp setup` (Claude Code, Cursor, VS Code, or
Codex; see [`eshu-hq/eshu#13284`](https://github.com/eshu-hq/eshu/issues/13284)
for `--hosted` URL/port issues and `--platform antigravity`), or to work on
command output, flags, and exit codes.

Don't use it to run the server or core-only local-runtime workflows (`admin`,
`api`, `graph`, `mcp start`, `serve`, `w`, `watch`) — those live in the core
`eshu` binary from [eshu-hq/eshu](https://github.com/eshu-hq/eshu) — or as a
one-command full stack (see
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy)). For the 11 remaining
deferred EXTRACT commands (`docs`, `scan`, `first-run`,
`first-run-benchmark`, `hosted-setup`, `hosted-onboard`, `assistant`,
`investigation`, `evidence`, `competitive-parity`,
`evidence-packet-dogfood`), use pinned core pre-release
`v0.0.3-pre-release-21` pending
[`eshu-hq/eshu#13290`](https://github.com/eshu-hq/eshu/issues/13290).

## Quickstart

### Before you start

`eshu` is a thin HTTP client. It needs two things from outside this repo:

- **A running Eshu API server.** This repo doesn't ship one. Point
  `ESHU_SERVICE_URL` at it (the default is `http://localhost:8080`). To
  stand one up, see [eshu-deploy](https://github.com/eshu-hq/eshu-deploy).
- **An API token, if your server requires auth.** Set `ESHU_API_KEY`. It's
  sent as a bearer token only when set. Details are in
  [Auth setup](docs/guides/auth-setup.md).

`eshu version` and `eshu --help` run with no server at all. Every query
command (`eshu list` and friends) needs the server. You don't need any
sibling repo checked out to install or run the CLI.

### Install

Pick one. The examples use `v0.1.1`, the latest release when this was
written; swap in the tag you want.

**Pre-built binary** — `v0.1.1` on
[GitHub Releases](https://github.com/eshu-hq/eshu-cli/releases) ships
**Linux `x86_64`** and **macOS `arm64`** (`SHA256SUMS.txt`). Starting with the
next tagged release (`eshu-hq/eshu#13282`), `.github/workflows/release.yml`
builds all four targets (**Linux `x86_64`/`arm64`** and **macOS
`arm64`/`x86_64`**) with canonical `SHA256SUMS` (and `SHA256SUMS.txt` alias).
For Windows or before the next release tag is cut, build from source with Go
`1.26.12` below.

```bash
# macOS arm64 shown; on Linux x86_64 use eshu-linux-x86_64 instead.
mkdir -p ~/bin && cd ~/bin
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/eshu-macos-arm64
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/SHA256SUMS.txt
shasum -a 256 -c --ignore-missing SHA256SUMS.txt   # Linux: sha256sum -c --ignore-missing SHA256SUMS.txt
chmod +x eshu-macos-arm64 && mv eshu-macos-arm64 eshu
./eshu version                                      # Eshu v0.1.1
```

Put `~/bin` on your `PATH` so the later examples can say plain `eshu`.

[Release](docs/release.md) also shows how to verify the build
provenance attestation with `gh attestation verify`.

**Container image** from GHCR. It ships `linux/amd64` and `linux/arm64`,
and it holds just the `eshu` binary (no shell):

```bash
docker run --rm ghcr.io/eshu-hq/eshu-cli:v0.1.1 --help
```

Tags are `vX.Y.Z` for releases, plus `latest` and `main` for the newest
main build. Inside a container, `localhost` is the container itself, so
pass a service URL it can reach:

```bash
docker run --rm \
  -e ESHU_SERVICE_URL=http://host.docker.internal:8080 \
  -e ESHU_API_KEY \
  ghcr.io/eshu-hq/eshu-cli:v0.1.1 list
```

(`host.docker.internal` works on Docker Desktop. On Linux, add
`--add-host=host.docker.internal:host-gateway`.) Release-tag images stamp
that tag into the binary, so `version` prints it; `main` images stamp the
short commit SHA instead.

**From source**, with Go `1.26.12` (see [`go.mod`](go.mod)) — works on any
platform supported by Go:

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

`eshu version` prints one line, `Eshu <version>` (source builds report
`dev`). If that works, the binary runs. `eshu list` then calls
`GET /api/v0/repositories` against your service and prints the reply, so
a JSON response there means you're connected. Run `eshu --help` any time
you want the full command list.

## Documentation

| Guide | What you will find |
| --- | --- |
| [Documentation index](docs/README.md) | The map of every page below |
| [Getting started](docs/getting-started/README.md) | Install the binary or image and answer your first command |
| [Guides](docs/guides/README.md) | Operate, credentials and profiles, and troubleshooting, step by step |
| [Concepts](docs/concepts/README.md) | How a command becomes an HTTP call, and which commands touch local files instead |
| [Configuration reference](docs/reference/configuration.md) | Flags, env vars, profiles, saved settings, and exit codes |
| [Architecture](docs/architecture/README.md) | Place in Eshu, components, and stack |
| [Diagrams](docs/diagrams/README.md) | Every diagram, with captions and text versions |
| [Release](docs/release.md) | Versioned binaries, checksums, and upgrades |

## Related repos

[eshu](https://github.com/eshu-hq/eshu) holds the core.
[eshu-api](https://github.com/eshu-hq/eshu-api) is the HTTP front door,
[eshu-mcp](https://github.com/eshu-hq/eshu-mcp) serves the MCP tool catalog to
AI assistants, and
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy) runs the full stack.
New to Eshu? Start at
[Start Here](https://github.com/eshu-hq/eshu/blob/main/docs/public/start-here.md),
read the [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md),
or browse the [Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md).

## Development

`make ci` runs the same checks as CI (lint, test, race). Go files stay
at or under 500 lines.

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) and
[docs/contributing/README.md](docs/contributing/README.md) for local checks and
PR guidelines. Maintainers working on CLI parity and command compatibility can
also consult the contract records under [`docs/contract/`](docs/contract/).
See [SECURITY.md](SECURITY.md) if you need to report a vulnerability (please
don't use a public issue). The license is MIT; see [LICENSE](LICENSE). Sources
also carry `SPDX-License-Identifier: MIT`. And please never commit credentials
or `.env` files.
