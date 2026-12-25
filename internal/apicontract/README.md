# `internal/apicontract`

Minimal pure HTTP/API wire DTO types shared by `internal/apicontract/playbook`
and `internal/apicontract/toolcatalog`.

## Contents

- `capability.go`: `CapabilitySupport`, `CapabilityRegistration`, and
  `HardcodedSecretCapability`.
- `envelope.go`: `QueryProfile` and `GraphBackend` type aliases and profile
  constants re-exported from `internal/runtime/profile`.
- `truth.go`: `TruthLevel` and `AnswerTruthClass` wire constants.

## Dependencies

Imports only `internal/runtime/profile` (no storage, query, or server
dependencies).
