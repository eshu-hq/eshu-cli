# Local Host Wire Client (`local-host/v1`)

## Purpose

`internal/cli/localhost` implements the `eshu-cli` client side of the core
`local-host/v1` subprocess wire protocol. When `eshu vuln-scan repo` runs
without an explicit `--service-url` / `ESHU_SERVICE_URL`, `cmd/eshu/vuln_scan.go`
delegates local runtime startup and bootstrap indexing to the core `eshu` binary
over this bounded subprocess boundary.

## Ownership boundary

This package owns only the cross-binary wire contract:

- **Binary discovery and handshake** (`ResolveBinary`, `ValidateHandshake`):
  resolves `ESHU_LOCAL_HOST_BIN` or probes `eshu-core` then `eshu` on `PATH`
  (skipping the running `eshu-cli` executable so it never self-re-execs), and
  verifies `local-host handshake --protocol local-host/v1`.
- **Session lifecycle** (`StartSession`, `ValidateDiscoveryRecord`,
  `Session.Close`): launches `local-host session --protocol local-host/v1`,
  reads a single bounded (64 KiB) redacted JSON discovery line, validates that
  `api_url` is a loopback HTTP endpoint (`127.0.0.1` or `::1`), and tears down
  the child idempotently via stdin EOF, `SIGTERM`, and a bounded `SIGKILL`
  fallback.
- **Bootstrap handoff** (`Session.RunBootstrap`): invokes
  `local-host bootstrap-index --protocol local-host/v1 <workspace-root> -- <args...>`
  so database DSNs and graph credentials remain strictly inside the core process.

It never imports server, storage, graph, supervisor, or Cobra packages, and
never reads flags or calls `os.Exit`.

## Exported surface

- Constants: `ProtocolV1`, `ProtocolV1Version`, `DefaultProfile`,
  `EnvLocalHostBin`
- Types: `HandshakeRecord`, `SessionDiscoveryRecord`, `StartOptions`, `Session`
- Functions and methods: `ValidateHandshake`, `ValidateDiscoveryRecord`,
  `ResolveBinary`, `StartSession`, `(*Session).RunBootstrap`,
  `(*Session).Close`

## Dependencies

Direct imports (verified to match `go list -f '{{.Imports}}' ./internal/cli/localhost`
by `TestDirectImportsMatchREADME`):

<!-- imports:begin -->
- `bufio`
- `bytes`
- `context`
- `encoding/json`
- `errors`
- `fmt`
- `io`
- `net`
- `net/url`
- `os`
- `os/exec`
- `path/filepath`
- `slices`
- `strconv`
- `strings`
- `sync`
- `syscall`
- `time`
<!-- imports:end -->

Standard library only; zero internal Eshu packages and zero external modules.

## Gotchas / invariants

- **Never self-re-exec.** Both `ESHU_LOCAL_HOST_BIN` and `PATH` discovery skip
  any candidate resolving to the current process executable (`os.Executable`
  canonical path or `os.SameFile`).
- **Loopback-only `api_url`.** Any non-`http`, non-loopback, credential-bearing,
  or malformed `api_url` fails closed and terminates the child before returning.
- **No orphan children.** Startup errors, validation failures, timeouts, and
  repeated `Close()` calls all stop and reap the child process.
- **Zero credentials cross the boundary.** Discovery records carry only the
  redacted loopback `api_url` and metadata; Postgres DSNs and graph credentials
  stay inside the core binary.
