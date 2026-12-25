// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadTruthSurfaceEmbedded(t *testing.T) {
	t.Parallel()

	surface, err := LoadTruthSurface("")
	if err != nil {
		t.Fatalf("LoadTruthSurface(\"\") error = %v", err)
	}
	if surface.SchemaVersion != TruthSurfaceSchemaVersion {
		t.Fatalf("schema_version = %q, want %q", surface.SchemaVersion, TruthSurfaceSchemaVersion)
	}
	if len(surface.CoreCommands) == 0 {
		t.Fatal("expected non-empty core_commands")
	}
	if len(surface.HTTPEndpoints) == 0 {
		t.Fatal("expected non-empty http_endpoints")
	}

	hasMCPStart := false
	for _, cmd := range surface.CoreCommands {
		if commandKey(cmd.Path) == "mcp start" {
			hasMCPStart = true
			break
		}
	}
	if !hasMCPStart {
		t.Fatal("embedded truth surface missing core command 'mcp start'")
	}

	hasMCPPost := false
	for _, ep := range surface.HTTPEndpoints {
		if ep.Method == "POST" && ep.Path == "/mcp" {
			hasMCPPost = true
			break
		}
	}
	if !hasMCPPost {
		t.Fatal("embedded truth surface missing POST /mcp")
	}
}

func TestLoadTruthSurfaceOverrideAndValidation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	validPath := filepath.Join(dir, "valid.json")
	validPayload := `{
  "schema_version": "docs-truth-surface.v1",
  "core_commands": [{"path": ["custom", "run"], "allows_args": true}],
  "http_endpoints": [{"method": "GET", "path": "/api/v0/custom"}]
}`
	if err := os.WriteFile(validPath, []byte(validPayload), 0o600); err != nil {
		t.Fatalf("write valid surface: %v", err)
	}
	surface, err := LoadTruthSurface(validPath)
	if err != nil {
		t.Fatalf("LoadTruthSurface(valid) error = %v", err)
	}
	if len(surface.CoreCommands) != 1 || commandKey(surface.CoreCommands[0].Path) != "custom run" || !surface.CoreCommands[0].AllowsArgs {
		t.Fatalf("unexpected core_commands: %+v", surface.CoreCommands)
	}

	badCases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "invalid json",
			content: "{bad",
			wantErr: "parse truth surface",
		},
		{
			name:    "wrong schema version",
			content: `{"schema_version":"docs-truth-surface.v99","core_commands":[{"path":["a"]}],"http_endpoints":[{"method":"GET","path":"/x"}]}`,
			wantErr: "unsupported schema_version",
		},
		{
			name:    "empty core_commands",
			content: `{"schema_version":"docs-truth-surface.v1","core_commands":[],"http_endpoints":[{"method":"GET","path":"/x"}]}`,
			wantErr: "core_commands must be non-empty",
		},
		{
			name:    "empty http_endpoints",
			content: `{"schema_version":"docs-truth-surface.v1","core_commands":[{"path":["a"]}],"http_endpoints":[]}`,
			wantErr: "http_endpoints must be non-empty",
		},
		{
			name:    "empty command path",
			content: `{"schema_version":"docs-truth-surface.v1","core_commands":[{"path":[]}],"http_endpoints":[{"method":"GET","path":"/x"}]}`,
			wantErr: "empty path",
		},
		{
			name:    "empty endpoint method",
			content: `{"schema_version":"docs-truth-surface.v1","core_commands":[{"path":["a"]}],"http_endpoints":[{"method":"","path":"/x"}]}`,
			wantErr: "must declare method and path",
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "_")+".json")
			if err := os.WriteFile(p, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			_, err := LoadTruthSurface(p)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("LoadTruthSurface(%s) err = %v, want substring %q", tc.name, err, tc.wantErr)
			}
		})
	}

	if _, err := LoadTruthSurface(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected error for missing override file")
	}
}

func TestMergeCommandsDeduplicatesAndCombinesAllowsArgs(t *testing.T) {
	t.Parallel()

	core := []CommandTruth{
		{Path: []string{"mcp", "start"}, AllowsArgs: false},
		{Path: []string{"index"}, AllowsArgs: true},
		{Path: []string{""}, AllowsArgs: false},
	}
	cli := []CommandTruth{
		{Path: []string{"index"}, AllowsArgs: false},
		{Path: []string{"demo", "up"}, AllowsArgs: false},
		{Path: []string{"docs", "verify"}, AllowsArgs: true},
	}

	merged := MergeCommands(core, cli)
	if len(merged) != 4 {
		t.Fatalf("merged len = %d, want 4: %+v", len(merged), merged)
	}
	got := map[string]bool{}
	for _, cmd := range merged {
		got[commandKey(cmd.Path)] = cmd.AllowsArgs
	}
	if !got["index"] {
		t.Fatal("expected merged 'index' to keep AllowsArgs=true")
	}
	if !got["docs verify"] {
		t.Fatal("expected merged 'docs verify' to have AllowsArgs=true")
	}
	if _, ok := got["mcp start"]; !ok {
		t.Fatal("expected merged 'mcp start'")
	}
	if _, ok := got["demo up"]; !ok {
		t.Fatal("expected merged 'demo up'")
	}
}
