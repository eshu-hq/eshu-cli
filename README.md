# eshu-cli

Status: pre-release. You can build and run the `eshu` command today.
Some commands still point you at the core binary. That's expected, not a
bug.

`eshu-cli` is how you talk to Eshu from a terminal. Eshu maps code and
cloud systems into a graph (things and how they connect), and most of us
would rather type `eshu list` than hand-write HTTP calls. So that's the
deal: you run a command, we call the Eshu API, and we print JSON you can
read or pipe into something else. This repo holds the commands and their
API clients. It doesn't store the graph and it doesn't run the server.
That work stays in the core.

```mermaid
flowchart LR
    U[You in a terminal] -->|eshu list, eshu find, ...| C[eshu-cli<br/>this repo]
    C -->|HTTP| A[Eshu API / core]
    A --> G[(Graph and durable stores)]
```

Put simply: your keystrokes become an HTTP call, and the reply becomes
output on your screen. Query commands only ever talk over HTTP. A few
setup-flavoured commands (`install`, `index`, `config set`,
`mcp setup --write`) work on local files and binaries instead, and
[Concepts: boundaries](docs/concepts/boundaries.md) draws that line exactly.

## Is this the repo you want?

Use it to query Eshu from a terminal or script, to wire an AI editor up
to Eshu with `eshu mcp setup` (Claude Code, Cursor, VS Code, or Codex), or to work on command output, flags, and
exit codes.

Don't use it to run the server (that's the core or `eshu-api`), for
admin repair work (stub commands will send you to the core binary), or
as a one-command full stack (see
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy)).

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

**Pre-built binary** (Linux x86_64 or macOS arm64) from
[GitHub Releases](https://github.com/eshu-hq/eshu-cli/releases):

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

**Container image** from GHCR. It's `linux/amd64` only, and it holds just
the `eshu` binary (no shell). On an arm64 host Docker runs it under
emulation and prints a platform warning:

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
`--add-host=host.docker.internal:host-gateway`.) The image doesn't stamp a
release version, so `version` prints `Eshu dev` there; check the tag you
pulled instead.

**From source**, with Go 1.26.11 (see `go.mod`):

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
| [CLI contract](docs/contract/8874-eshu-cli-contract.md) | Supported version pairs, credentials, and boundaries |
| [Command inventory](docs/contract/cli_extraction_inventory.md) | Every command, flag, and exit behaviour, classified |

## Related repos

[eshu](https://github.com/eshu-hq/eshu) holds the core.
[eshu-api](https://github.com/eshu-hq/eshu-api) is the HTTP front door,
[eshu-mcp](https://github.com/eshu-hq/eshu-mcp) serves tools to AI
assistants, and [eshu-deploy](https://github.com/eshu-hq/eshu-deploy)
runs the full stack. New to Eshu? Start at
[Start Here](https://github.com/eshu-hq/eshu/blob/main/docs/public/start-here.md) or browse the 31-repo
[Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md).

## Development

`make ci` runs the same checks as CI (lint, test, race). Go files stay
at or under 500 lines.

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) for the local checks and
[SECURITY.md](SECURITY.md) if you need to report a vulnerability (please
don't use a public issue). The license is MIT; see [LICENSE](LICENSE). Sources also carry
`SPDX-License-Identifier: MIT`. And please never commit credentials or
`.env` files.
