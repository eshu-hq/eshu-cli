// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package specs

import _ "embed"

// DocsTruthSurfaceJSON is the embedded docs-truth-surface.v1.json snapshot
// synced from the core repository.
//
//go:embed docs-truth-surface.v1.json
var DocsTruthSurfaceJSON []byte

// FactKindRegistryYAML is the embedded fact-kind-registry.v1.yaml snapshot
// synced from the core repository so offline extension-index verification
// rejects core-owned fact kinds.
//
//go:embed fact-kind-registry.v1.yaml
var FactKindRegistryYAML []byte
