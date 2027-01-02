# `internal/cli/pack`

Implementation package for the `eshu pack` command family:

- `validate`: offline correlation-pack decoding, normalization, schema validation, canonical SHA-256 digest computation, and optional manifest consistency verification via `github.com/eshu-hq/eshu-sdk/rulepack` and `rulepack/manifest`.
- `test`: offline six-cell correlation-DSL conformance runner (`schema-validation`, `positive-admission`, `negative-suppression`, `ambiguous-abstention`, `determinism`, `retraction-lifecycle`) with shard and `--list-cells` support via `rulepack/conformance`.
- `diff`: deterministic evaluation diff against local fact fixtures (`rulepack/evaluator`) or live HTTP shadow-plan diff against `POST /api/v0/rule-packs/diff`.

## Boundary Contract

- Zero database, Neo4j, SQLite, or `github.com/eshu-hq/eshu/go/internal` imports.
- Local disk access is read-only over operator-supplied pack, manifest, fixture, and fact files.
- Remote diff requests use only the HTTP client interface and classify status codes through `internal/cli/apierr`.
