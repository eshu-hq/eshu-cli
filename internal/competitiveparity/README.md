# `internal/competitiveparity`

Offline gate validator and renderer for `competitive_parity_gate.v1` artifacts.
Scores caller-supplied surface inventories against peer-baseline expectations
across actionability, evidence clarity, reproducibility, reader usefulness, and
peer-baseline coverage.

## Ownership boundary

This package performs pure validation and deterministic JSON/Markdown rendering
over in-memory inventories. Inventory assembly and local exercises live in
`internal/cli/compparity`, and Cobra wiring lives in
`cmd/eshu/competitive_parity_cmd.go`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/competitiveparity`):

- Standard library: `bytes`, `encoding/json`, `fmt`, `sort`, `strings`
