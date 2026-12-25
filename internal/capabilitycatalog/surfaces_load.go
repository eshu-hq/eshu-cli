// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package capabilitycatalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// embeddedSurfaceInventory is the committed, generated surface inventory
// artifact embedded for offline CLI inspection.
//
//go:embed data/surface-inventory.generated.json
var embeddedSurfaceInventory []byte

// RawSurfaceArtifact returns the committed surface inventory artifact bytes.
func RawSurfaceArtifact() []byte {
	return embeddedSurfaceInventory
}

// LoadSurfaceInventory returns the embedded, generated surface inventory.
func LoadSurfaceInventory() (SurfaceInventory, error) {
	return decodeSurfaceInventory(embeddedSurfaceInventory)
}

func decodeSurfaceInventory(raw []byte) (SurfaceInventory, error) {
	var inv SurfaceInventory
	if err := json.Unmarshal(raw, &inv); err != nil {
		return SurfaceInventory{}, fmt.Errorf("decode embedded surface inventory: %w", err)
	}
	return inv, nil
}
