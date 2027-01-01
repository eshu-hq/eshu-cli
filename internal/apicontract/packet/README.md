# `internal/apicontract/packet`

Investigation evidence packet wire contract (`investigation_evidence_packet.v2`):
the envelope every investigation family builds, the per-family builders, and
the render, validate, and identity helpers.

## Contents

- `envelope.go`, `build.go`, `validate.go`, `identity.go`: packet types,
  assembly, identity/digest stamping, and validation gates.
- `render.go`: `ParseInvestigationPacketFormat`, `RenderInvestigationPacket`
  (JSON, Markdown, HTML).
- `drift.go`, `supply_chain.go`, `supply_chain_types.go`,
  `supply_chain_provenance_types.go`, `deployable_unit.go`: family builders and
  wire DTOs.
- `readiness*.go`, `source_state.go`: readiness normalization, classification,
  and source-state age helpers.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/apicontract/packet`):

- Standard library: `crypto/sha256`, `database/sql`, `encoding/hex`,
  `encoding/json`, `fmt`, `html`, `slices`, `sort`, `strings`, `time`
- External: `github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/apicontract`,
  `github.com/eshu-hq/eshu-cli/internal/apicontract/answer`,
  `github.com/eshu-hq/eshu-cli/internal/apicontract/evidence`
