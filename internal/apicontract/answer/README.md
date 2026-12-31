# `internal/apicontract/answer`

Answer-packet and answer-metadata wire contract shared by CLI packet builders
and reporting consumers.

## Contents

- `packet.go`: `AnswerPacket`, `AnswerPacketInput`, `NewAnswerPacket`,
  `ClassifyAnswerTruth`, `FreshnessReason`,
  `FreshnessNextCheckAsRecommendedCall`, and `CloneTruthEnvelope`.
- `metadata.go`: `AnswerMetadata`, `AnswerMetadataSchemaVersion`,
  `AttachAnswerMetadata`, `BuildAnswerMetadata`, `AnswerMetadataFromData`, and
  `AnswerMetadata.WithDefaults`.
- `packet_companion.go`: `AnswerPacketCompanionInput`,
  `WithAnswerPacketCompanion`, `CodeTopicAnswerSummary`,
  `CodeTopicAnswerLimitations`, `CodeTopicEvidenceHandles`, and
  `ServiceStoryAnswerData`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/apicontract/answer`):

- Standard library: `fmt`, `sort`, `strings`
- External: `github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/apicontract`,
  `github.com/eshu-hq/eshu-cli/internal/apicontract/evidence`
