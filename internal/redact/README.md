# `internal/redact`

Deterministic keyed redaction helpers (`String`, `Bytes`, `Scalar`,
`IsRedactedValue`), versioned sensitive-key `RuleSet` classification, and the
`HostedGovernanceRegistry` synthetic canary checker used by share-safe artifact
validators such as `internal/evidencebundle`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/redact`):

- Standard library: `bytes`, `crypto/hmac`, `crypto/sha256`,
  `encoding/binary`, `encoding/hex`, `encoding/json`, `fmt`, `math`, `strconv`,
  `strings`, `unicode`
