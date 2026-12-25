// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/demo"
)

func TestDemoCommand_HelpAndMissingComposeErrors(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(demo.EnvComposeFile, "")

	// Root `demo` prints help without error.
	root := newDemoCommand()
	var helpOut bytes.Buffer
	root.SetOut(&helpOut)
	root.SetErr(&helpOut)
	root.SetArgs([]string{})
	if err := root.Execute(); err != nil {
		t.Fatalf("demo help Execute(): %v", err)
	}
	if !strings.Contains(helpOut.String(), "eshu demo up") {
		t.Fatalf("demo help missing usage: %s", helpOut.String())
	}

	// Each subcommand fails cleanly when no compose overlay exists.
	for _, sub := range []string{"up", "down", "status"} {
		t.Run(sub+"_missing_compose", func(t *testing.T) {
			cmd := newDemoCommand()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs([]string{sub})
			err := cmd.Execute()
			if err == nil {
				t.Fatalf("demo %s succeeded without compose file", sub)
			}
			if !strings.Contains(err.Error(), demo.EnvComposeFile) {
				t.Fatalf("demo %s error %q should mention %s", sub, err.Error(), demo.EnvComposeFile)
			}
		})
	}
}

func TestDemoCommand_SubcommandsWithFakeDocker(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	composeFile := filepath.Join(dir, "compose", demo.ComposeFileName)
	t.Setenv(demo.EnvComposeFile, composeFile)
	// Point PATH at an empty directory so docker preflight fails deterministically
	// without ever touching a real Docker daemon, exercising both human and --json
	// output paths in runDemoUp, runDemoDown, and runDemoStatus.
	t.Setenv("PATH", t.TempDir())

	for _, tc := range []struct {
		name string
		args []string
		json bool
	}{
		{"up_human", []string{"up"}, false},
		{"up_json", []string{"up", "--json"}, true},
		{"down_human", []string{"down"}, false},
		{"down_json", []string{"down", "--json"}, true},
		{"status_human", []string{"status"}, false},
		{"status_json", []string{"status", "--json"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newDemoCommand()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs(tc.args)

			err := cmd.Execute()
			if err == nil {
				t.Fatalf("demo %v expected error with empty PATH", tc.args)
			}
			if tc.json {
				var env demo.Envelope
				if decErr := json.Unmarshal(out.Bytes(), &env); decErr != nil {
					t.Fatalf("decode json envelope: %v\nraw: %s", decErr, out.String())
				}
				if env.Error == nil || env.Error.Message == "" {
					t.Fatalf("expected non-empty error in JSON envelope: %+v", env)
				}
			}
		})
	}
}

func TestDemoBenchmarkCommand_JSONAndStdin(t *testing.T) {
	raw, err := json.Marshal(passingDemoEnvelope())
	if err != nil {
		t.Fatal(err)
	}

	cmd := newDemoBenchmarkCommand()
	var out bytes.Buffer
	cmd.SetIn(bytes.NewReader(raw))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--mode", "warm", "--images", "present", "--target", "10m", "--json"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("demo-benchmark --json stdin: %v\n%s", err, out.String())
	}
	var verdict demo.BenchmarkVerdict
	if err := json.Unmarshal(out.Bytes(), &verdict); err != nil {
		t.Fatalf("decode verdict: %v\n%s", err, out.String())
	}
	if !verdict.Pass {
		t.Fatalf("verdict.Pass = false, want true")
	}

	// Bad JSON on stdin returns decode error.
	badCmd := newDemoBenchmarkCommand()
	badCmd.SetIn(strings.NewReader("{bad"))
	badCmd.SetOut(&bytes.Buffer{})
	badCmd.SetErr(&bytes.Buffer{})
	if err := badCmd.Execute(); err == nil || !strings.Contains(err.Error(), "decode demo envelope") {
		t.Fatalf("expected decode error, got %v", err)
	}

	// Missing envelope file returns read error.
	missCmd := newDemoBenchmarkCommand()
	missCmd.SetOut(&bytes.Buffer{})
	missCmd.SetErr(&bytes.Buffer{})
	missCmd.SetArgs([]string{"--envelope", filepath.Join(t.TempDir(), "missing.json")})
	if err := missCmd.Execute(); err == nil {
		t.Fatal("expected error for missing envelope file")
	}
}
