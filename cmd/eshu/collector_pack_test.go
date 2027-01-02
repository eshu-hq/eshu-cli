// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func collectorPackTestdata(elem ...string) string {
	return filepath.Join(append([]string{"..", "..", "internal", "cli", "collectorpack", "testdata"}, elem...)...)
}

func newTestCollectorPackSubcommand(t *testing.T, args ...string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	leaf, _, err := newCollectorPackCommand().Find(args)
	if err != nil || leaf == nil {
		t.Fatalf("find collector-pack %v: %v", args, err)
	}
	var stdout bytes.Buffer
	leaf.SetOut(&stdout)
	leaf.SetErr(&bytes.Buffer{})
	leaf.SetIn(strings.NewReader(""))
	return leaf, &stdout
}

func TestCollectorPackCommandsRegistered(t *testing.T) {
	lockCommandTree(t)
	for _, args := range [][]string{
		{"collector-pack"},
		{"collector-pack", "validate"},
		{"collector-pack", "test"},
	} {
		cmd, _, err := rootCmd.Find(args)
		if err != nil || cmd == nil || cmd.Name() != args[len(args)-1] {
			t.Fatalf("command %v not registered (err=%v)", args, err)
		}
	}
}

func TestCollectorPackValidateCommand(t *testing.T) {
	packPath := collectorPackTestdata("packs", "pagerduty.yaml")

	cmd, stdout := newTestCollectorPackSubcommand(t, "validate")
	setCmdFlags(t, cmd, map[string]string{"json": "true"})
	if err := cmd.RunE(cmd, []string{packPath}); err != nil {
		t.Fatalf("collector-pack validate error = %v", err)
	}
	if !strings.Contains(stdout.String(), `"valid": true`) {
		t.Fatalf("stdout = %q", stdout.String())
	}

	textCmd, textOut := newTestCollectorPackSubcommand(t, "validate")
	if err := textCmd.RunE(textCmd, []string{packPath}); err != nil {
		t.Fatalf("collector-pack validate text error = %v", err)
	}
	if !strings.Contains(textOut.String(), "VALID ") || !strings.Contains(textOut.String(), "digest=sha256:") {
		t.Fatalf("textOut = %q", textOut.String())
	}

	badPath := collectorPackTestdata("invalid", "unknown-field.yaml")
	badCmd, badOut := newTestCollectorPackSubcommand(t, "validate")
	if err := badCmd.RunE(badCmd, []string{badPath}); err == nil {
		t.Fatal("expected error for invalid pack")
	}
	if !strings.Contains(badOut.String(), "INVALID ") {
		t.Fatalf("badOut = %q", badOut.String())
	}

	missingCmd, _ := newTestCollectorPackSubcommand(t, "validate")
	if err := missingCmd.RunE(missingCmd, []string{filepath.Join(t.TempDir(), "missing.yaml")}); err == nil {
		t.Fatal("expected error for missing pack")
	}
}

func TestCollectorPackTestCommand(t *testing.T) {
	packPath := collectorPackTestdata("packs", "pagerduty.yaml")
	fixturesPath := collectorPackTestdata("packs", "pagerduty.fixtures.yaml")

	listCmd, listOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, listCmd, map[string]string{"list-cells": "true"})
	if err := listCmd.RunE(listCmd, nil); err != nil {
		t.Fatalf("collector-pack test --list-cells error = %v", err)
	}
	if !strings.Contains(listOut.String(), "pagination-and-bounds") {
		t.Fatalf("listOut = %q", listOut.String())
	}

	listJSONCmd, listJSONOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, listJSONCmd, map[string]string{"list-cells": "true", "json": "true"})
	if err := listJSONCmd.RunE(listJSONCmd, nil); err != nil {
		t.Fatalf("collector-pack test --list-cells --json error = %v", err)
	}
	if !strings.Contains(listJSONOut.String(), `"suite": "collector-pack"`) {
		t.Fatalf("listJSONOut = %q", listJSONOut.String())
	}

	noArgCmd, _ := newTestCollectorPackSubcommand(t, "test")
	if err := noArgCmd.RunE(noArgCmd, nil); err == nil {
		t.Fatal("expected error when pack path missing without --list-cells")
	}

	runCmd, runOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, runCmd, map[string]string{
		"fixtures": fixturesPath,
		"json":     "true",
	})
	if err := runCmd.RunE(runCmd, []string{packPath}); err != nil {
		t.Fatalf("collector-pack test error = %v\n%s", err, runOut.String())
	}
	if !strings.Contains(runOut.String(), `"status": "passed"`) {
		t.Fatalf("runOut = %q", runOut.String())
	}

	shardCmd, shardOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, shardCmd, map[string]string{"shard": "1/3"})
	if err := shardCmd.RunE(shardCmd, []string{packPath}); err != nil {
		t.Fatalf("collector-pack test --shard error = %v\n%s", err, shardOut.String())
	}
	if !strings.Contains(shardOut.String(), "Suite: collector-pack") {
		t.Fatalf("shardOut = %q", shardOut.String())
	}

	corpusCmd, corpusOut := newTestCollectorPackSubcommand(t, "test")
	if err := corpusCmd.RunE(corpusCmd, []string{collectorPackTestdata()}); err != nil {
		t.Fatalf("collector-pack test corpus error = %v\n%s", err, corpusOut.String())
	}

	failDir := t.TempDir()
	failPack := filepath.Join(failDir, "pagerduty.yaml")
	raw, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failPack, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	badFixtures := filepath.Join(failDir, "bad.fixtures.yaml")
	if err := os.WriteFile(badFixtures, []byte("schema_version: 1\npositive:\n  - id: fail-pos\n    cassette: missing.yaml\n    expect_facts:\n      incident_routing.observed_pagerduty_service: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failCmd, failOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, failCmd, map[string]string{"fixtures": badFixtures, "json": "true"})
	if err := failCmd.RunE(failCmd, []string{failPack}); err == nil {
		t.Fatal("expected error for failing conformance")
	}
	if !strings.Contains(failOut.String(), `"status": "failed"`) {
		t.Fatalf("failOut = %q", failOut.String())
	}

	emptyShardCmd, emptyShardOut := newTestCollectorPackSubcommand(t, "test")
	setCmdFlags(t, emptyShardCmd, map[string]string{"shard": "7/7", "json": "true"})
	if err := emptyShardCmd.RunE(emptyShardCmd, []string{packPath}); err == nil {
		t.Fatal("expected error for empty shard 7/7")
	}
	if emptyShardOut.Len() != 0 {
		t.Fatalf("empty shard stdout = %q, want empty (no checks:null report)", emptyShardOut.String())
	}
}
