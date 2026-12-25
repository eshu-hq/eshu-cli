# ADR-0001: Query path goes over HTTP only

## Status

Accepted. Recorded from the
[CLI contract](../contract/8874-eshu-cli-contract.md) and the
[command inventory](../contract/cli_extraction_inventory.md), which
classify every command by what it touches.

## Context

The CLI was extracted from the core binary. In the old home it could
reach server internals directly; as its own repo it must not. At the
same time, a terminal tool legitimately does a few local jobs
(installing a managed binary, saving settings, writing editor config),
so a blanket "HTTP for everything" claim would be false — and was, in
older wording.

## Decision

Query commands go through HTTP only. They never open the graph store,
a database table, or a queue, and the CLI holds no server storage
handles at all. Local disk or subprocess actions happen only where
explicitly named by design:
`install nornicdb`, the `index` and `scan` hand-offs to
`eshu-bootstrap-index` (plus `first-run` reusing `scan`),
`config set`, `mcp setup --write`, `assistant install/uninstall`
(writing managed guidance blocks in project assistant instruction
files), and `demo` (`docker compose` exec against an operator-supplied
`docker-compose.demo.yaml` overlay plus HTTP readiness/question
probes). Core-retained stubs (`admin`, `graph`, `watch`, `w`) point at
the core binary; deferred EXTRACT stubs point at pinned pre-release
`v0.0.3-pre-release-21` and their tracking issue (`eshu-hq/eshu#13311`
for `docs`, `eshu-hq/eshu#13312` for `investigation`, `evidence`,
`evidence-packet-dogfood`, and `competitive-parity`).

## Consequences

- The boundary is auditable per command — see
  [Boundaries](../concepts/boundaries.md), which names the code behind
  each local path.
- Scripts can trust that a query command's only side effect is an HTTP
  call and printed JSON (plus an exit code).
- The cost: anything the API doesn't expose stays a stub until the
  core grows an endpoint. That's deliberate friction, not a bug.
