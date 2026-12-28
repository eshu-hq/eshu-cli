// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPureGoBoundary pins the eshu-cli module boundary: with CGO disabled the
// dependency closure must stay free of SQLite, tree-sitter, embedded-Postgres,
// and cgo runtime packages, and must never import the core eshu Go module.
// The local SQLite graph lives in the separate eshu-local companion binary;
// eshu-cli only delegates to it.
func TestPureGoBoundary(t *testing.T) {
	// Resolve the repo root relative to the test's working directory
	// (the package dir). runtime.Caller breaks under -trimpath, where
	// recorded source paths are module-relative rather than absolute.
	repoRoot := filepath.Clean(filepath.Join("..", ".."))

	cmd := exec.Command("go", "list", "-deps", "./...")
	cmd.Dir = repoRoot
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CGO_ENABLED=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		if exitErr, isExit := err.(*exec.ExitError); isExit {
			t.Fatalf("go list -deps failed: %v\n%s", err, exitErr.Stderr)
		}
		t.Fatalf("go list -deps failed: %v", err)
	}

	forbidden := []string{
		"sqlite",
		"eshulocal",
		"eshu-local",
		"tree-sitter",
		"embedded-postgres",
		"runtime/cgo",
		"github.com/eshu-hq/eshu/go",
	}
	for _, pkg := range strings.Fields(string(out)) {
		for _, bad := range forbidden {
			if strings.Contains(pkg, bad) {
				t.Fatalf("pure-Go boundary violated: package %q in CGO_ENABLED=0 closure (matched %q)", pkg, bad)
			}
		}
	}
}
