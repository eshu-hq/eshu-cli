# Getting started with eshu-cli

Fastest path from nothing to a working `eshu` command.

## What you need first

`eshu` is a thin HTTP client, so a few things live outside this repo:

- **A running Eshu API server.** This repo doesn't ship one. You'll
  point `ESHU_SERVICE_URL` at it (default `http://localhost:8080`). To
  stand one up, see [eshu-deploy](https://github.com/eshu-hq/eshu-deploy).
- **An API token, if your server requires auth.** Set `ESHU_API_KEY`;
  it's sent as a bearer token only when set. See
  [Auth setup](../guides/auth-setup.md).
- **Go 1.26.12 (see `go.mod`), only if you build from source.** The
  binary and image paths below need no Go toolchain.

`eshu version` and `eshu --help` work with no server. Query commands such
as `eshu list` need one. No sibling repo checkout is required.

## 1. Get the binary

Pick one path. The examples use `v0.1.1`, the latest release when this
was written; swap in the tag you want.

### Pre-built binary

Releases publish `eshu-linux-x86_64` and `eshu-macos-arm64` on
[GitHub Releases](https://github.com/eshu-hq/eshu-cli/releases), with a
`SHA256SUMS.txt` next to them:

```bash
# macOS arm64 shown; on Linux x86_64 use eshu-linux-x86_64 instead.
mkdir -p ~/bin && cd ~/bin
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/eshu-macos-arm64
curl -fsSL -O https://github.com/eshu-hq/eshu-cli/releases/latest/download/SHA256SUMS.txt
shasum -a 256 -c --ignore-missing SHA256SUMS.txt   # Linux: sha256sum -c --ignore-missing SHA256SUMS.txt
chmod +x eshu-macos-arm64 && mv eshu-macos-arm64 eshu
eshu version                                        # Eshu v0.1.1
```

Make sure `~/bin` is on your `PATH`. [Release](../release.md) covers the
provenance attestation check too.

### Container image

The image is published to GHCR for `linux/amd64` and `linux/arm64`
and holds only the `eshu` binary (distroless, no shell). Release tags
publish `vX.Y.Z`; pushes to main publish `latest` and `main`.

```bash
docker run --rm ghcr.io/eshu-hq/eshu-cli:v0.1.1 --help
```

Inside a container `localhost` is the container itself, so give it a URL
it can reach and pass your key through from your shell:

```bash
docker run --rm \
  -e ESHU_SERVICE_URL=http://host.docker.internal:8080 \
  -e ESHU_API_KEY \
  ghcr.io/eshu-hq/eshu-cli:v0.1.1 list
```

`host.docker.internal` works on Docker Desktop; on Linux add
`--add-host=host.docker.internal:host-gateway`. Release-tag images stamp
that tag into the binary, so `version` prints `Eshu vX.Y.Z`; `main`
images stamp the short commit SHA instead. Only untagged local builds
print `Eshu dev`.

### From source

```bash
go build -o /tmp/eshu ./cmd/eshu
/tmp/eshu version
```

`eshu version` prints one line, `Eshu <version>` (source builds report
`dev`). If that works, the binary runs. The rest of this page says
`eshu`; use `/tmp/eshu` if you built into `/tmp`.

## 2. Point it at your service

```bash
export ESHU_SERVICE_URL=http://localhost:8080
export ESHU_API_KEY='change-me'
```

Prefer saved settings? `eshu config set` writes them to
`~/.eshu/.env` — [Auth setup](../guides/auth-setup.md) covers both
routes and the order they win in.

## 3. Make your first call

```bash
eshu list
```

That calls `GET /api/v0/repositories` and prints the reply, so a JSON
response means you're connected. Run `eshu --help` any time you want the
full command list, and `eshu <command> --help` for any command's flags —
that help is generated from the code, so trust it over any doc,
including this one.

## Where next?

- [Operate](../guides/operate.md) — install options and the three
  checks that prove it works.
- [Concepts](../concepts/README.md) — which commands only ever talk
  HTTP, and which few touch local files.
- [Troubleshoot](../guides/troubleshoot.md) — `request failed`, `401`s,
  and `STUB:` messages explained.
