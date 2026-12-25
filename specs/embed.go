// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package specs embeds published contract specifications shipped with eshu-cli.
package specs

import _ "embed"

// DocsTruthSurfaceJSON is the embedded docs-truth-surface.v1.json snapshot
// synced from the core repository.
//
//go:embed docs-truth-surface.v1.json
var DocsTruthSurfaceJSON []byte
