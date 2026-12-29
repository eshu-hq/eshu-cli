# AGENTS.md

Contributor and automation guide for `github.com/eshu-hq/eshu-cli`.

## Repository scope and boundaries

- `eshu-cli` is the standalone, pure-Go user-facing CLI for Eshu. Query
  commands talk to Eshu API and MCP services over HTTP only.
- Never import `github.com/eshu-hq/eshu/go/internal/...`, SQLite, tree-sitter,
  embedded-Postgres, or `runtime/cgo` (`cmd/eshu/local_boundary_test.go` and
  `scripts/check-census.sh` fail closed on boundary drift).
- Local-disk behavior is strictly limited to the paths documented in
  [docs/concepts/boundaries.md](docs/concepts/boundaries.md) (`config`,
  `mcp setup --write`, `assistant install/uninstall`, `index`/`scan` helper
  delegation, `local` delegation to `eshu-local`, `vuln-scan` loopback
  `local-host/v1`, `demo` Docker Compose, and `docs verify`).
- Never add `replace` directives to `go.mod` or commit a `go.work` file.

## Local verification commands

Run these before pushing changes:

```bash
make ci
bash scripts/check-parity.sh
bash scripts/check-census.sh
bash scripts/check-nofork.sh --fetch
bash scripts/check-tier1-parity.sh check </dev/null
git diff --check
```

Notes:
- `make ci` runs `filecap`, `go vet ./...`, `golangci-lint run ./...`,
  `golangci-lint fmt --diff ./...`, `go mod tidy` cleanliness, `go build ./...`,
  `go test ./... -count=1`, and `go test -race` with coverage floor enforcement
  (`COVERAGE_FLOOR` in `Makefile`, pinned equal to `.github/workflows/ci.yml`
  by `ci_workflow_test.go`).
- Redirect `</dev/null` when running `scripts/check-tier1-parity.sh check` in a
  pseudo-TTY so stdin-reading test cases (such as `service-report` with no
  `--from`) receive EOF cleanly.

## Repository invariants

- **500-line cap:** every `.go` file must stay at or under 500 lines (`make filecap`).
- **SPDX headers:** every `.go` file carries `// SPDX-License-Identifier: MIT`
  and `// Copyright (c) 2025-2026 eshu-hq`.
- **Package documentation:** every non-test Go package keeps a `doc.go`. When
  editing a package with a `doc_lockstep_test.go` (for example
  `internal/cli/demo`), keep its `README.md` dependency/surface sections aligned.
- **Formatting and lint:** `gofumpt` via `golangci-lint fmt` and the exact
  linter set in `.golangci.yml` (no ad-hoc exclusions without a linked issue).
- **Moved-package freeze:** files listed in `docs/internal/pins/tier*.md` are
  checked by `scripts/check-nofork.sh`. Any intentional change to a pinned file
  must record its exact unified diff in `testdata/parity/deltas/<path>.patch`
  and update the sha256 entry in the corresponding pin table. Destination-authored
  files and packages are excluded in `scripts/check-nofork.sh`, and internal
  closure counts are pinned in `scripts/check-census.sh`.
- **Outbound trace propagation:** all outbound HTTP calls to Eshu API and MCP
  services propagate W3C `traceparent` (and `tracestate` when supplied alongside
  a valid `TRACEPARENT`) via `internal/cli/traceprop`. See
  [docs/reference/telemetry.md](docs/reference/telemetry.md).
- **Zero credential logging:** never print API keys, MCP tokens, DSNs, or raw
  credentials to stdout, stderr, or artifacts. Route operator-facing endpoints
  and free text through `internal/cli/evidredact` / `internal/urlredact`.
- **Output streams:** keep stdout clean for JSON/envelopes and command results;
  send errors and warnings to stderr.

## Key documentation

- [README.md](README.md) — quickstart and documentation map
- [CONTRIBUTING.md](CONTRIBUTING.md) — CI lane triggers and local checks
- [docs/reference/configuration.md](docs/reference/configuration.md) — flags, env vars, profiles, and exit codes
- [docs/reference/telemetry.md](docs/reference/telemetry.md) — W3C trace propagation, stdout/stderr, and credential hygiene
- [docs/concepts/boundaries.md](docs/concepts/boundaries.md) — HTTP vs local-disk ownership
