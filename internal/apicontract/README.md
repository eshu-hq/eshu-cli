# `internal/apicontract`

Pure HTTP/API wire DTO types, envelope/truth/freshness vocabulary, and row-value
helpers shared across `internal/apicontract/*`, `internal/cli/*`, and
`internal/packetdogfood`.

## Contents

- `capability.go`: `CapabilitySupport`, `CapabilityRegistration`, and
  `HardcodedSecretCapability`.
- `drift.go`: `DriftedAttributeView`.
- `envelope.go`: `EnvelopeMIMEType`, `QueryProfile`, `GraphBackend`, profile
  parsers/normalizers, and `AppendReason` / `NonEmptyStrings`.
- `freshness.go`: `FreshnessCause`, `FreshnessNextCheck`, and cause validation.
- `helpers.go`: `MapValue`, `MapSliceValue`, `StringSliceValue`,
  `UniqueSortedStrings`, and `CopyMap`.
- `rowvalue.go`: `StringVal`, `BoolVal`, `IntVal`, and `StringSliceVal`.
- `truth.go`: `TruthLevel`, `TruthBasis`, `FreshnessState`, `TruthFreshness`,
  `TruthEnvelope`, `AnswerTruthClass`, `ErrorCode`, `ErrorEnvelope`, and
  `ResponseEnvelope`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/apicontract`):

- Standard library: `fmt`, `sort`, `strings`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/runtime/profile`
