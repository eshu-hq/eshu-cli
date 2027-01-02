# `internal/cli/collectorpack`

Implementation package for the `eshu collector-pack` command family:

- `validate`: offline collector-pack/v1 decoding, SSRF and secret-safety checks, `factschema` kind lookup, and canonical `sha256:` digest computation via `github.com/eshu-hq/eshu-sdk/collectorpack`.
- `test`: offline six-cell cassette conformance runner (`schema-validation`, `positive-emission`, `negative-suppression`, `redaction-and-secret-safety`, `determinism`, `pagination-and-bounds`) with shard and `--list-cells` support via `collectorpack/conformance`.

## Boundary Contract

- Zero database, Neo4j, SQLite, or `github.com/eshu-hq/eshu/go/internal` imports.
- Local disk access is read-only over operator-supplied pack, fixture, cassette, and corpus files.
- Conformance replays recorded HTTP cassettes and never opens a network connection.
