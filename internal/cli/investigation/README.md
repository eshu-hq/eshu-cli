# `internal/cli/investigation`

Logic behind `eshu investigation export`: maps operator scope flags into an
Eshu HTTP API call, converts the envelope response or HTTP transport error into
an `investigation_evidence_packet.v2` (including refusal packets), renders JSON,
Markdown, or HTML, and writes the artifact.

## Ownership boundary

This package owns scope parsing, HTTP envelope fetching, refusal classification,
packet assembly orchestration, and artifact writing. The packet wire contract
and renderers belong to `internal/apicontract/packet`. Cobra flags, API client
construction, and stream resolution stay in `cmd/eshu/investigation_cmd.go`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/cli/investigation`):

- Standard library: `fmt`, `io`, `net/url`, `os`, `strings`
- External: `github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/apicontract/packet`,
  `github.com/eshu-hq/eshu-cli/internal/cli/apierr`
