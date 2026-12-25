// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localhost implements the client side of the core `local-host/v1`
// subprocess wire protocol used by `eshu vuln-scan repo` when no remote Eshu
// service URL is configured.
//
// # Ownership boundary
//
// This package holds zero server, database, graph, or supervisor internals: it
// never opens Postgres, never reads or writes owner records, never constructs
// DSNs, and never handles graph credentials. Its sole responsibility is:
//
//   - Resolving a core `eshu` binary (via ESHU_LOCAL_HOST_BIN or PATH lookup of
//     `eshu-core` then `eshu`, skipping the running `eshu-cli` executable so it
//     never self-re-execs) and verifying capability through
//     `local-host handshake --protocol local-host/v1`.
//   - Starting a `local-host session --protocol local-host/v1` subprocess,
//     reading one bounded, redacted JSON discovery record from stdout,
//     validating that `api_url` is a loopback HTTP endpoint, and owning an
//     idempotent stdin-EOF + SIGTERM (+ SIGKILL fallback) shutdown lifecycle.
//   - Delegating `eshu-bootstrap-index` runs to
//     `local-host bootstrap-index --protocol local-host/v1 <workspace-root> -- <args...>`
//     so all database and graph credentials stay inside the core process.
//
// It imports only the Go standard library and never reads cobra flags or calls
// os.Exit.
package localhost
