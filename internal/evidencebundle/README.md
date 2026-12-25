# `internal/evidencebundle`

Deterministic `evidence_bundle.v1` schema, demo and live builders, JSON
renderer, and share-safety validator.

## Ownership boundary

Pure composer and validator over caller-supplied snapshots (`BuildDemoBundle`,
`BuildLiveBundle`, `Validate`, `StampValidation`, `RenderJSON`). Performs no
network, filesystem, or database I/O; CLI transport and flag wiring live in
`internal/cli/evbundle` and `cmd/eshu/evidence.go`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/evidencebundle`):

- Standard library: `bytes`, `crypto/sha256`, `encoding/hex`, `encoding/json`,
  `fmt`, `regexp`, `sort`, `strings`, `time`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/redact`
- SDK: `github.com/eshu-hq/eshu-sdk/runtimecontract/status`
