// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package capabilitycatalog

import (
	"strings"
	"testing"
)

func TestLoadReturnsEmbeddedCatalog(t *testing.T) {
	t.Parallel()

	if len(RawArtifact()) == 0 {
		t.Fatal("RawArtifact() is empty")
	}
	cat, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cat.Version == "" {
		t.Fatal("Load() returned empty Version")
	}
	if len(cat.Entries) == 0 {
		t.Fatal("Load() returned zero entries")
	}
	if len(cat.Authorization.Roles) == 0 {
		t.Fatal("Load() returned zero authorization roles")
	}
}

func TestDecodeCatalogRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := decodeCatalog([]byte("{not-json"))
	if err == nil || !strings.Contains(err.Error(), "decode embedded capability catalog") {
		t.Fatalf("decodeCatalog() error = %v, want decode error", err)
	}
}

func TestLoadSurfaceInventoryReturnsEmbeddedSurfaces(t *testing.T) {
	t.Parallel()

	if len(RawSurfaceArtifact()) == 0 {
		t.Fatal("RawSurfaceArtifact() is empty")
	}
	inv, err := LoadSurfaceInventory()
	if err != nil {
		t.Fatalf("LoadSurfaceInventory() error = %v", err)
	}
	if inv.Version == "" {
		t.Fatal("LoadSurfaceInventory() returned empty Version")
	}
	counts := map[SurfaceCategory]int{}
	for _, s := range inv.Surfaces {
		counts[s.Category]++
	}
	for _, want := range []SurfaceCategory{SurfaceAPIRoute, SurfaceMCPTool, SurfaceConsolePage} {
		if counts[want] == 0 {
			t.Errorf("surface inventory has zero %q entries", want)
		}
	}
	cats := AllSurfaceCategories()
	if len(cats) != 6 {
		t.Fatalf("AllSurfaceCategories() len = %d, want 6", len(cats))
	}
}

func TestDecodeSurfaceInventoryRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := decodeSurfaceInventory([]byte("{not-json"))
	if err == nil || !strings.Contains(err.Error(), "decode embedded surface inventory") {
		t.Fatalf("decodeSurfaceInventory() error = %v, want decode error", err)
	}
}
