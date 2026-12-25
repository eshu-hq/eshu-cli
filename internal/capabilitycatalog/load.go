// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package capabilitycatalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// embeddedCatalog is the committed, generated catalog artifact embedded for
// offline CLI inspection without parsing specs.
//
//go:embed data/catalog.generated.json
var embeddedCatalog []byte

// RawArtifact returns the committed catalog artifact bytes as embedded.
func RawArtifact() []byte {
	return embeddedCatalog
}

// Load returns the embedded, generated capability catalog.
func Load() (Catalog, error) {
	return decodeCatalog(embeddedCatalog)
}

func decodeCatalog(raw []byte) (Catalog, error) {
	var catalog Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return Catalog{}, fmt.Errorf("decode embedded capability catalog: %w", err)
	}
	return catalog, nil
}
