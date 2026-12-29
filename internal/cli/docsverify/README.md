# CLI Docs Verify Family

## Purpose

Implements `eshu docs verify`: bounded Markdown inventory, deterministic claim
extraction, and active verification against Eshu truth sources without Postgres
or core-internal imports.

## Ownership boundary

Owns the docs truth surface loader (`LoadTruthSurface`, `MergeCommands`),
bounded Markdown inventory (`InventoryDocuments`, `EnvironmentTruth`),
workspace/API claim resolvers (`NewLocalPathResolver`,
`LocalContainerImageResolver`, `APIContainerImageResolver`,
`NewTerraformAddressResolver`), the active verifier (`NewVerifier`, `Verify`),
and the canonical text/JSON output formatters (`NewEnvelope`, `RenderText`,
`WriteJSON`).

Does not own process wiring, Cobra flags, or exit codes; `cmd/eshu/docs.go`
parses flags, walks the Cobra command tree, resolves `--image-truth auto` and
`ESHU_DOCS_TRUTH_FILE`, rejects `--persist` fail-closed, and maps findings to
process exit codes.

## Exported surface

| Symbol | What callers use it for |
| --- | --- |
| `Verify`, `VerifyOptions`, `Deps`, `Result` | Run one bounded docs verification pass end to end |
| `LoadTruthSurface`, `TruthSurface`, `CommandTruth`, `HTTPEndpointTruth`, `MergeCommands` | Load and validate `docs-truth-surface.v1.json` (embedded or override) and merge core + CLI commands |
| `NewVerifier`, `Verifier`, `VerifierOptions` | Verify explicit `DocumentInput` slices against configured truth sources |
| `InventoryDocuments`, `Inventory`, `EnvironmentTruth` | Collect bounded Markdown inputs and reachable `ESHU_*` env-var truth |
| `TruthRoot`, `NewLocalPathResolver`, `LocalContainerImageResolver`, `APIContainerImageResolver`, `APIImageClientConfig`, `NewTerraformAddressResolver` | Workspace and supply-chain API truth resolvers |
| `NormalizeImageTruthMode`, `NormalizeContainerImageRefClaim`, `ContainerImageRefsFromText`, `NormalizeTerraformAddressClaim` | Canonical claim normalizers |
| `NewEnvelope`, `Envelope`, `EnvelopeData`, `EnvelopeError`, `RenderText`, `WriteJSON` | Canonical `--json` envelope and text summary formatting |

## Dependencies

Exact `go list -f '{{.Imports}}'` list:

`[context crypto/rand crypto/sha256 encoding/hex encoding/json errors fmt github.com/eshu-hq/eshu-cli/internal/cli/traceprop github.com/eshu-hq/eshu-cli/specs io io/fs net/http net/url os path path/filepath regexp sort strings sync time]`

One internal dependency beyond this package itself — `internal/cli/traceprop`
for outbound W3C trace propagation (`check_count cli/docsverify 2` in
`scripts/check-census.sh`) — zero Postgres or `pgx` imports, and zero
third-party libraries.

## Telemetry

Outbound HTTP requests from `APIContainerImageResolver` to the Eshu
supply-chain API propagate W3C `traceparent` (and `tracestate` when supplied
alongside a valid `TRACEPARENT`) via `internal/cli/traceprop`. This package
emits no spans or metrics of its own; operator-visible output is written only
to the `io.Writer` passed to `RenderText` or `WriteJSON`.

## Gotchas / invariants

- **Incomplete scans never manufacture contradictions.** When a workspace scan
  hits its file cap, encounters an oversized manifest, or fails to parse
  malformed HCL/JSON, unmatched claims report `missing_evidence` rather than
  `contradicted`.
- **Bounded HTTP reads.** `APIContainerImageResolver` wraps HTTP response reads
  with `io.LimitReader` (default 4 MiB) and drains bodies cleanly; transport
  errors, HTTP errors, error envelopes, and oversized responses degrade to
  `missing_evidence`.
- **Workspace confinement.** `NewLocalPathResolver` refuses to stat absolute
  paths or relative paths that escape the resolved workspace root.

## Related docs

- [`cmd/eshu/docs.go`](../../../cmd/eshu/docs.go) — Cobra wiring, `--persist`
  fail-closed check, and exit code mapping.
- [`specs/embed.go`](../../../specs/embed.go) — embedded
  `docs-truth-surface.v1.json` snapshot.
