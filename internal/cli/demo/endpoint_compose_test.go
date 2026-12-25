// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveComposeFile_AllLookupPaths(t *testing.T) {
	t.Parallel()

	t.Run("explicit env override wins", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ComposeFileName), []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		want := "/custom/path/docker-compose.demo.yaml"
		got, err := ResolveComposeFile(root, lookup(map[string]string{EnvComposeFile: want}))
		if err != nil {
			t.Fatalf("ResolveComposeFile: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("cwd root docker-compose.demo.yaml", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		want := filepath.Join(root, ComposeFileName)
		if err := os.WriteFile(want, []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveComposeFile(root, lookup(nil))
		if err != nil {
			t.Fatalf("ResolveComposeFile: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("cwd compose/docker-compose.demo.yaml (eshu-deploy root)", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		want := filepath.Join(root, "compose", ComposeFileName)
		if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(want, []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveComposeFile(root, lookup(nil))
		if err != nil {
			t.Fatalf("ResolveComposeFile: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("parent compose/docker-compose.demo.yaml (subdirectory inside eshu-deploy)", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		want := filepath.Join(root, "compose", ComposeFileName)
		if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(want, []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		nested := filepath.Join(root, "docs", "run-locally")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveComposeFile(nested, lookup(nil))
		if err != nil {
			t.Fatalf("ResolveComposeFile: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("precedence prefers root docker-compose.demo.yaml over compose subdir in same dir", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		direct := filepath.Join(root, ComposeFileName)
		subdir := filepath.Join(root, "compose", ComposeFileName)
		if err := os.MkdirAll(filepath.Dir(subdir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(direct, []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(subdir, []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveComposeFile(root, lookup(nil))
		if err != nil {
			t.Fatalf("ResolveComposeFile: %v", err)
		}
		if got != direct {
			t.Fatalf("got %q, want direct %q before compose subdir %q", got, direct, subdir)
		}
	})

	t.Run("not found error names both paths, ESHU_DEMO_COMPOSE_FILE, and eshu-deploy", func(t *testing.T) {
		t.Parallel()
		_, err := ResolveComposeFile(t.TempDir(), lookup(nil))
		if err == nil {
			t.Fatal("expected error when no overlay exists")
		}
		msg := err.Error()
		for _, want := range []string{
			ComposeFileName,
			"compose/" + ComposeFileName,
			EnvComposeFile,
			"eshu-deploy",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("error %q missing %q", msg, want)
			}
		}
	})
}

func TestLoadManifest_EmbeddedFallbackAndOnDiskOverride(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	// No on-disk file at ManifestPath: embedded manifest loads cleanly.
	embedded, err := LoadManifest(ManifestPath)
	if err != nil {
		t.Fatalf("LoadManifest(ManifestPath) embedded fallback: %v", err)
	}
	if len(embedded.Questions) < 5 {
		t.Fatalf("embedded manifest has %d questions, want >= 5", len(embedded.Questions))
	}

	// Explicit missing non-default path still fails closed.
	if _, err := LoadManifest(filepath.Join(dir, "other.yaml")); err == nil {
		t.Fatal("LoadManifest on missing explicit path returned nil error")
	}

	// On-disk override at ManifestPath takes precedence over embedded copy.
	overridePath := filepath.Join(dir, ManifestPath)
	if err := os.MkdirAll(filepath.Dir(overridePath), 0o755); err != nil {
		t.Fatal(err)
	}
	customYAML := `questions:
  - id: custom_override
    question: "Custom question?"
    surface:
      kind: http
      ref: "GET /api/v0/custom"
    expected_answer:
      required_response_fields:
        - status
`
	if err := os.WriteFile(overridePath, []byte(customYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	overridden, err := LoadManifest(ManifestPath)
	if err != nil {
		t.Fatalf("LoadManifest(ManifestPath) on-disk override: %v", err)
	}
	if len(overridden.Questions) != 1 || overridden.Questions[0].ID != "custom_override" {
		t.Fatalf("on-disk override did not win: got %+v", overridden.Questions)
	}
}
