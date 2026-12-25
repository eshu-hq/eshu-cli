# `internal/cli/evidpacket`

Logic behind `eshu evidence-packet-dogfood`: reading captured benchmark bytes
from a file or reader, rendering a scored verdict as an operator-facing text
report, and formatting the failure summary line.

## Ownership boundary

This package owns benchmark input acquisition and verdict presentation. Cobra
flags, stream wiring, `ParseBenchmark`/`Score` orchestration, and exit-code
mapping stay in `cmd/eshu/evidence.go`. Benchmark parsing and scoring belong to
`internal/packetdogfood`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/cli/evidpacket`):

- Standard library: `fmt`, `io`, `os`, `strings`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/packetdogfood`
