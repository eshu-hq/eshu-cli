// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package specs

import (
	"encoding/json"
	"testing"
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
