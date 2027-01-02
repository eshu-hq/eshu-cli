// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package specs

import (
	"encoding/json"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestEmbeddedDocsTruthSurfaceIsValidJSON(t *testing.T) {
	t.Parallel()

	if len(DocsTruthSurfaceJSON) == 0 {
		t.Fatal("DocsTruthSurfaceJSON is empty")
	}
	var parsed struct {
		SchemaVersion string            `json:"schema_version"`
		CoreCommands  []json.RawMessage `json:"core_commands"`
		HTTPEndpoints []json.RawMessage `json:"http_endpoints"`
	}
	if err := json.Unmarshal(DocsTruthSurfaceJSON, &parsed); err != nil {
		t.Fatalf("unmarshal DocsTruthSurfaceJSON: %v", err)
	}
	if parsed.SchemaVersion != "docs-truth-surface.v1" {
		t.Fatalf("schema_version = %q, want docs-truth-surface.v1", parsed.SchemaVersion)
	}
	if len(parsed.CoreCommands) == 0 {
		t.Fatal("core_commands is empty")
	}
	if len(parsed.HTTPEndpoints) == 0 {
		t.Fatal("http_endpoints is empty")
	}
}

func TestEmbeddedFactKindRegistryIsValidYAML(t *testing.T) {
	t.Parallel()

	if len(FactKindRegistryYAML) == 0 {
		t.Fatal("FactKindRegistryYAML is empty")
	}
	var parsed struct {
		Families map[string]struct {
			Kinds []string `yaml:"kinds"`
		} `yaml:"families"`
	}
	if err := yaml.Unmarshal(FactKindRegistryYAML, &parsed); err != nil {
		t.Fatalf("unmarshal FactKindRegistryYAML: %v", err)
	}
	if len(parsed.Families) == 0 {
		t.Fatal("families is empty")
	}
	var allKinds []string
	for _, family := range parsed.Families {
		allKinds = append(allKinds, family.Kinds...)
	}
	for _, want := range []string{"ci.artifact", "attestation.statement"} {
		if !slices.Contains(allKinds, want) {
			t.Fatalf("FactKindRegistryYAML missing core fact kind %q", want)
		}
	}
}
