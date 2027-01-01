# `internal/apicontract`

CLI-local HTTP/API wire DTO and response-map helpers shared by
`internal/apicontract/answer` and `internal/apicontract/packet`. Shared truth,
freshness, profile, capability, and row-value contracts come directly from
`github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract`.

## Contents

- `drift.go`: `DriftedAttributeView`.
- `helpers.go`: `ServiceStoryItemLimit`, `ContextStoryItemLimit`, `MapValue`,
  `MapSliceValue`, `StringSliceValue`, `UniqueSortedStrings`, `CopyMap`,
  `AppendUniqueString`, `FirstNonEmptyString`, `CleanMetadataString`, `MaxInt`,
  `MetadataString`, and `NonEmptyStrings`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/apicontract`):

- Standard library: `sort`, `strings`
