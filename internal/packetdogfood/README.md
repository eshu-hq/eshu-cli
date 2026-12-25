# `internal/packetdogfood`

Pure, deterministic scorer for the investigation evidence packet dogfood
benchmark (`evidence_packet_dogfood.v1`). Parses captured benchmark JSON and
scores `evidence_packet` against `raw_files` and `eshu_tools` baselines across
family coverage, answer correctness, answer time, token efficiency, and missing
evidence clarity.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/packetdogfood`):

- Standard library: `encoding/json`, `fmt`, `sort`, `strings`
