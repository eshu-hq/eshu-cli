// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryDocumentsBoundsAndSkipsDirs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, rel := range []string{
		"a.md",
		"b.mdx",
		"c.markdown",
		"ignore.txt",
		".git/ignored.md",
		"node_modules/ignored.md",
		"vendor/ignored.md",
	} {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte("# "+rel+"\n"+strings.Repeat("a", 64)), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	inv, err := InventoryDocuments(VerifyOptions{
		Path:             root,
		Limit:            2,
		MaxDocumentBytes: 16,
	})
	if err != nil {
		t.Fatalf("InventoryDocuments error = %v", err)
	}
	if !inv.Truncated {
		t.Fatal("expected Truncated=true at limit=2")
	}
	if len(inv.Documents) != 2 {
		t.Fatalf("documents = %d, want 2", len(inv.Documents))
	}
	if !inv.Documents[0].ContentTruncated || len(inv.Documents[0].Content) != 16 {
		t.Fatalf("expected ContentTruncated with 16 bytes, got truncated=%v len=%d", inv.Documents[0].ContentTruncated, len(inv.Documents[0].Content))
	}
	if !strings.HasPrefix(inv.Documents[0].RevisionID, "sha256:") {
		t.Fatalf("unexpected revision id: %q", inv.Documents[0].RevisionID)
	}

	// Changing a byte past MaxDocumentBytes must change RevisionID.
	aPath := filepath.Join(root, "a.md")
	origDoc, err := readDocumentInput(aPath, 16)
	if err != nil {
		t.Fatalf("readDocumentInput orig: %v", err)
	}
	if err := os.WriteFile(aPath, []byte("# a.md\n"+strings.Repeat("b", 64)), 0o600); err != nil {
		t.Fatalf("rewrite a.md: %v", err)
	}
	nextDoc, err := readDocumentInput(aPath, 16)
	if err != nil {
		t.Fatalf("readDocumentInput next: %v", err)
	}
	if origDoc.RevisionID == nextDoc.RevisionID {
		t.Fatal("expected RevisionID to change when bytes beyond maxBytes change")
	}

	if _, err := InventoryDocuments(VerifyOptions{Path: filepath.Join(root, "does-not-exist")}); err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestEnvironmentTruthDiscoversReferenceDocs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	refDir := filepath.Join(root, "docs", "public", "reference")
	if err := os.MkdirAll(refDir, 0o700); err != nil {
		t.Fatalf("mkdir refDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "environment-variables.md"), []byte("`ESHU_CUSTOM_ALPHA`\n`ESHU_PREFIX_*`\n"), 0o600); err != nil {
		t.Fatalf("write env ref: %v", err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "environment-runtime.md"), []byte("`ESHU_CUSTOM_BETA`\n"), 0o600); err != nil {
		t.Fatalf("write split env ref: %v", err)
	}
	docPath := filepath.Join(root, "docs", "guide.md")
	if err := os.WriteFile(docPath, []byte("# guide\n"), 0o600); err != nil {
		t.Fatalf("write guide: %v", err)
	}

	got := map[string]bool{}
	for _, name := range EnvironmentTruth(docPath) {
		got[name] = true
	}
	for _, want := range []string{"ESHU_SERVICE_URL", "ESHU_DOCS_TRUTH_FILE", "ESHU_CUSTOM_ALPHA", "ESHU_CUSTOM_BETA"} {
		if !got[want] {
			t.Fatalf("EnvironmentTruth missing %q", want)
		}
	}
	if got["ESHU_PREFIX_"] {
		t.Fatal("wildcard prefix ESHU_PREFIX_* should not be recorded as a concrete env var")
	}

	// Verify env reference reads are bounded at maxEnvReferenceBytes.
	oversized := strings.Repeat(" ", maxEnvReferenceBytes+64) + "`ESHU_BEYOND_BOUND_SECRET_CHECK`\n"
	if err := os.WriteFile(filepath.Join(refDir, "environment-large.md"), []byte(oversized), 0o600); err != nil {
		t.Fatalf("write oversized env ref: %v", err)
	}
	for _, name := range EnvironmentTruth(docPath) {
		if name == "ESHU_BEYOND_BOUND_SECRET_CHECK" {
			t.Fatal("EnvironmentTruth read beyond maxEnvReferenceBytes cap")
		}
	}
}

func TestTruthRootPrefersEshuYAMLThenGit(t *testing.T) {
	t.Parallel()

	outer := t.TempDir()
	if err := os.MkdirAll(filepath.Join(outer, ".git"), 0o700); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	inner := filepath.Join(outer, "sub", "nested")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatalf("mkdir inner: %v", err)
	}
	root, ok := TruthRoot(inner)
	if !ok {
		t.Fatal("expected TruthRoot to succeed")
	}
	wantOuter, _ := filepath.EvalSymlinks(outer)
	if root != wantOuter {
		t.Fatalf("TruthRoot = %q, want %q", root, wantOuter)
	}

	sub := filepath.Join(outer, "sub")
	if err := os.WriteFile(filepath.Join(sub, ".eshu.yaml"), []byte("version: 1\n"), 0o600); err != nil {
		t.Fatalf("write .eshu.yaml: %v", err)
	}
	root2, ok := TruthRoot(inner)
	if !ok {
		t.Fatal("expected TruthRoot with .eshu.yaml to succeed")
	}
	wantSub, _ := filepath.EvalSymlinks(sub)
	if root2 != wantSub {
		t.Fatalf("TruthRoot with .eshu.yaml = %q, want %q", root2, wantSub)
	}

	if _, ok := TruthRoot(filepath.Join(outer, "nonexistent")); ok {
		t.Fatal("expected TruthRoot to return false for nonexistent path")
	}
}
