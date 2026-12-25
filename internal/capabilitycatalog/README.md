# `internal/capabilitycatalog`

Read-only loader and wire types for Eshu's embedded generated capability
catalog (`data/catalog.generated.json`) and surface inventory
(`data/surface-inventory.generated.json`).

## Contents

- `catalog.go`: `Catalog`, `Entry`, `Surface`, `SurfaceKind`, `EntryProfile`,
  `ProofSignal`, and authorization metadata types.
- `load.go`: `Load` and `RawArtifact` over embedded `data/catalog.generated.json`.
- `surfaces.go`: `SurfaceInventory`, `SurfaceRecord`, `SurfaceCategory`,
  `AllSurfaceCategories`, and `CollectorContract`.
- `surfaces_load.go`: `LoadSurfaceInventory` and `RawSurfaceArtifact` over
  embedded `data/surface-inventory.generated.json`.
- `maturity.go`: `Maturity`, `ProfileSupport`, and `deriveMaturity`.
- `profiles.go`: runtime `Profile` constants.
- `readiness.go`: `ReadinessLane`, `AllReadinessLanes`, `Valid`, and
  `RequiresPromotionProof`.

## Dependencies

Standard library only (`embed`, `encoding/json`, `fmt`).
