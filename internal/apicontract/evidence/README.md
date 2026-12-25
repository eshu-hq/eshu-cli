# `internal/apicontract/evidence`

Evidence-citation contract and evidence-boundary disclosures for API and packet
responses.

## Contents

- `citation_handle.go`: `EvidenceCitationHandle`, `EvidenceCitationHandleKey`.
- `citation.go`: `EvidenceCitationResponse`, `EvidenceCitation`,
  `EvidenceCitationCoverage`, `EvidenceCitationProvenance`.
- `boundaries.go`: `EvidenceBoundariesFor`, `AttachEvidenceBoundaries`,
  `PostgresOnlyBoundary`, `BoundaryReasonPostgresOnly`.
- `pagination.go`: bounded pagination metadata types.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/apicontract/evidence`):

- Standard library: `sort`
