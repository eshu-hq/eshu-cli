# `internal/cli/evbundle`

Logic behind `eshu evidence bundle export` and `eshu evidence bundle validate`.
Builds both the deterministic fixture demo bundle and a live `evidence_bundle.v1`
bundle composed from the three stack-global status endpoints, renders stable
JSON, and prints the pass/fail validation verdict.

## Ownership boundary

This package owns status route mapping, build -> validate -> stamp -> render
ordering, and validation verdict rendering. Cobra flags, API client wiring, the
process clock (`time.Now`), and `--scope`/`--live` flag checks stay in
`cmd/eshu/evidence.go`. Bundle composition and privacy validation belong to
`internal/evidencebundle`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/cli/evbundle`):

- Standard library: `encoding/json`, `fmt`, `io`, `os`, `strings`, `time`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/evidencebundle`

## Invariants

- Validate before stamp: `StampValidation` runs only after `Validate` succeeds.
- Failed exports return `nil` bytes so callers never write unvalidated output.
- Any failing status route aborts `FetchLiveSnapshot`.
- `ExportLive` takes `now func() time.Time` and invokes it after the status
  fetch completes.
