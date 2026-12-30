# CLI Vulnerability Scan

## Purpose

This package holds what `eshu vuln-scan repo` and `eshu vuln-scan provider-parity`
actually do. `RunRepo` is the repo subcommand once its inputs are resolved: it
runs the scan and waits for readiness, resolves the repository, reads the
reducer-owned impact-findings envelope, decides whether the evidence behind it
is good enough to call the answer clean, stamps the performance block, and
writes the JSON envelope, the SARIF or VEX export, or the human summary. It
also holds the report builder, both export writers, the fail-closed guards, and
the provider-parity mapping. `cmd/eshu/vuln_scan.go` holds the cobra wrappers
around it.

In `eshu-cli`, `vuln-scan repo` runs against a configured Eshu service URL
(`--service-url` or `ESHU_SERVICE_URL`) when set, or auto-starts a local
runtime over the core `local-host/v1` subprocess boundary
(`internal/cli/localhost`, wired by `cmd/eshu/vuln_scan.go`). The local
supervisor (`localsupervisor` / `eshulocal`) and all database/graph credentials
stay in the core binary; if neither a configured service URL nor a compatible
core binary is available, `vuln-scan repo` fails closed with actionable
guidance.

## Ownership boundary

This package owns the vuln-scan decision and output surface: scope-plan
derivation, the fail-closed guards, exit classification, the report shape, both
export formats, and the provider-parity mapping.

It does not own:

- **Flags, streams, and exit codes.** Reading cobra flags, resolving
  `cmd.OutOrStdout()`, looking up `ESHU_SERVICE_URL` or a provider token in the
  environment, enforcing that a service URL is configured, building the API
  client, and turning a `Failure` into a process exit code all stay in
  `cmd/eshu`. `RunRepo` receives the streams, the client and the scan
  runtime through `RepoDeps` and the resolved flags through `RepoOptions`;
  nothing here reads a flag, calls `os.Exit`, or writes to `os.Stdout`.
- **The scan itself.** Target resolution, bootstrap hand-off, and readiness
  waiting live in `internal/cli/scan`, and its process seams (PATH lookup, the
  bootstrap child, the inherited environment) are wired by `cmd/eshu`.
  `RunRepo` calls `scan.Execute` with the `scan.Runtime` the wrapper hands it
  and starts no bootstrap child of its own. The scan result reaches the
  envelope through `Result.Scan`, typed `any`, which this package carries and
  never reads.
- **What a finding means.** Impact status, priority, and reachability are the
  reducer's verdicts. Nothing here recomputes them; the guards decide only
  whether the CLI trusts the evidence enough to report a clean answer.

## Exported surface

See [`doc.go`](doc.go) for the godoc contract. In outline:

- **Repo run** — `RunRepo`, `RepoDeps`, `RepoOptions`, `RepoClient`. The
  wrapper builds the deps and options and maps the returned `*Failure` onto
  its exit-error type; every other error is returned to the operator as is.
  `RepoClient` is exported because it is the declared type of
  `RepoDeps.Client`, not because a caller names it: the wrapper assigns its
  concrete `*APIClient` there, and the interface exists so the field's contract
  (a plain GET plus the envelope GET) can be read from godoc.
- **Result path** — `Result`, `Target`, `NewResult`, `FetchImpactFindings`,
  `ReadinessState`, `ApplyScope`, `RecordPerformance`, `EnvelopeFetcher`. These
  are the steps `RunRepo` composes.
- **Scope guards** — `ScopePlan`, `BuildScopePlan`, `ApplyScopedGuards`,
  `PackageRegistryMissingEvidence`, `IsReadyReadinessState`, `ResolveScopeMode`,
  `Performance`, `CapturePerformance`, and the `ScopeMode*` / `Missing*`
  constants.
- **Exit contract** — `Failure`, `ExitClassification`, `ExitMessage`,
  `ExitFailure`.
- **Report and output** — `Report` and its member types, `BuildReport`,
  `RenderSummary`, `ReachabilityFromFinding`, `RemediationFromFinding`.
- **Exports** — `WriteSARIF`, `WriteVEX`, `BuildVEXDocument`,
  `RemediationForVEX`, `ExportFormatSARIF`, `ExportFormatVEX`.
- **Provider parity** — `ParityOptions`, `ParitySource`, `ParityData`,
  `ParityEvidenceSource`, `ParityEvidenceFromReadiness`, `RenderParitySummary`,
  `EshuSource`, `MapEshuFindings`, `NormalizeProviderName`, `CleanStringSlice`.

## Dependencies

Internal packages (verified by `go list -f '{{.Imports}}' ./internal/cli/vulnscan`
and pinned by `doc_lockstep_test.go`):
- `internal/cli/jsonwrite` — the shared canonical-envelope JSON writer.
- `internal/cli/reposelector` — resolving the scanned root to a repository id.
- `internal/cli/scan` — running the scan and building fallback truth envelopes.
- `internal/exports` — shared SARIF snapshot types and writers.
- `internal/vulnerabilityparity` and `internal/vulnerabilityparityproof` —
  aggregate-only provider-parity comparison.

External SDK packages:
- `github.com/eshu-hq/eshu-sdk/runtimecontract/buildinfo` — tool version stamped into SARIF runs.

Neither `localsupervisor`, `eshulocal`, `storage`, nor Cobra is imported
directly or transitively (`scripts/check-census.sh` enforces this). Transport
is the `RepoClient` interface (a plain GET plus the envelope GET), not the
CLI's concrete API client. `doc_lockstep_test.go` pins the direct import set
and the `os` and `fmt` calls this package makes, so a new dependency or a new
piece of process contact fails a test until the docs name it.

## Telemetry

None. This package emits no metrics, spans, or structured logs — `rg
'telemetry\.|tracer\.Start|slog\.'` over the directory matches nothing. Its
observable output is the CLI's own: the JSON envelope's `scan_performance`
block (wall time, repository footprint, per-family fact counts, cache
freshness, stop threshold), the `scope_plan` block naming which guard fired,
and the process exit code.

## Gotchas / invariants

- **Under `--json`, `RunRepo` writes the envelope for every path that reaches
  the scan; the other outputs are written only for a verdict.** The JSON
  envelope is written for every outcome, with its `error` member set for every
  failure except the findings-present verdict (code 3), which is a successful
  scan that found something. An export (`--export sarif|vex`) and the human
  summary are written for success and for the three scanner verdicts (3, 4, 5)
  and skipped for any other error, because the run never produced a report to
  render. A write failure replaces the outcome. `finishRepo` holds those rules
  and `TestRunRepoOutputSelectionByOutcome` pins them for each of 3, 4 and 5
  against a preflight failure.
- **Local runtime shutdown runs before the document is written and never
  changes the verdict.** A `CloseLocalRuntime` error is appended to
  `Result.Warnings` and printed as a `Warning:` line on the stderr writer; the
  exit outcome is whatever the scan reached.
- **`RepoDeps.StartedAt` is the wrapper's clock, not `RunRepo`'s.** The wrapper
  takes it before starting or attaching to the local runtime, so the
  `scan_performance` wall time still covers that startup as it did when the
  flow lived in `package main`. A zero value means "now".
- **The truth fallback reads one environment variable indirectly.** When a
  path fails before the findings read returns a truth block, `finishRepo`
  builds one with `scan.Truth(..., scan.CurrentGraphBackend())`, and
  `CurrentGraphBackend` reads `ESHU_GRAPH_BACKEND`. That is provenance in the
  envelope, not a decision; the read lives in `internal/cli/scan`.
- **`Result.Scan` is `any` on purpose.** The scan result belongs to the `eshu
  scan` family in package main. Reading it here would pull that whole type tree
  across the boundary. The wrapper assigns it on every path that writes an
  envelope.
- **Guards run only on ready verdicts.** `ApplyScopedGuards` passes
  `not_configured`, `target_incomplete`, `evidence_incomplete`, and
  `readiness_unavailable` through untouched. Shadowing the server's own
  missing-evidence reasons with a CLI reason would hide why the scan stopped.
- **`--broad` relaxes one guard, not both.** It skips the advisory freshness
  check. Package-registry metadata is still required whenever the repository
  has observed dependencies, because that metadata is the join evidence between
  a dependency and an advisory.
- **Unknown freshness fails closed.** A `ready_*` verdict with a freshness value
  that is neither `fresh` nor `stale` is downgraded to `evidence_incomplete`,
  not accepted. The CLI cannot prove the evidence is current, and a clean answer
  it cannot prove is the wrong answer.
- **An unmapped impact status produces no VEX statement.** `vexStatus` returns
  empty for a status it does not know, and the caller skips the finding.
  `VEXStatementPolicy.NonStatementReadiness` tells a consumer that an absent
  statement means "not established", never "not affected".
- **Exit code 0 requires `ready_zero_findings`.** Everything else is 3 (findings
  present), 4 (evidence not established), or 5 (unsupported target evidence).
  An unrecognized state falls back to the finding count, and to 4 when there are
  none.
- **Export writers refuse rather than truncate.** An unresolved repository id or
  an unparseable `generated_at` fails the write; a scopeless SARIF run is worse
  for the ingesting tool than no file.

## Related docs

- [`cmd/eshu/vuln_scan.go`](../../../cmd/eshu/vuln_scan.go) — the cobra wrapper
  for `eshu vuln-scan repo` and `eshu vuln-scan provider-parity`.
- [`internal/cli/scan/README.md`](../scan/README.md) — the internal scan engine
  that `RunRepo` delegates indexing and readiness polling to.
