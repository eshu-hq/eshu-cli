// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = origStdout }()

	fn()

	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

// TestCoreRetainedStubsPointAtCoreBinary pins the RETAIN stub class: only
// admin/graph/watch/w redirect operators to the core eshu binary.
func TestCoreRetainedStubsPointAtCoreBinary(t *testing.T) {
	for _, name := range []string{"graph", "watch", "w", "admin"} {
		t.Run(name, func(t *testing.T) {
			cmd, _, err := rootCmd.Find([]string{name})
			if err != nil {
				t.Fatalf("find %q: %v", name, err)
			}
			if cmd == nil || cmd.Name() != name {
				t.Fatalf("command %q not registered", name)
			}
			var runErr error
			out := captureStdout(t, func() {
				runErr = cmd.RunE(cmd, []string{})
			})
			if runErr == nil {
				t.Fatalf("stub %q returned nil error, want removed-command error", name)
			}
			if !strings.Contains(strings.ToLower(runErr.Error()), "removed") {
				t.Fatalf("stub %q error %q does not name the removal contract", name, runErr.Error())
			}
			if !strings.Contains(out, "core eshu binary") {
				t.Fatalf("core stub %q guidance %q does not point at core binary", name, out)
			}
		})
	}
}

// TestDeferredExtractStubsPointAtPinnedPreRelease pins the deferred EXTRACT
// stub class: these commands were retired from core v0.1.0+ and are owned by
// eshu-cli, so their guidance must point at pinned v0.0.3-pre-release-21 and
// their tracking issue instead of falsely sending users to core main.
func TestDeferredExtractStubsPointAtPinnedPreRelease(t *testing.T) {
	deferredRoots := []struct {
		name  string
		issue string
	}{
		{"docs", "eshu-hq/eshu#13311"},
	}
	for _, tc := range deferredRoots {
		t.Run(tc.name, func(t *testing.T) {
			cmd, _, err := rootCmd.Find([]string{tc.name})
			if err != nil {
				t.Fatalf("find %q: %v", tc.name, err)
			}
			if cmd == nil || cmd.Name() != tc.name {
				t.Fatalf("command %q not registered", tc.name)
			}
			var runErr error
			out := captureStdout(t, func() {
				runErr = cmd.RunE(cmd, []string{})
			})
			if runErr == nil {
				t.Fatalf("stub %q returned nil error, want removed-command error", tc.name)
			}
			if !strings.Contains(strings.ToLower(runErr.Error()), "removed") {
				t.Fatalf("stub %q error %q does not name the removal contract", tc.name, runErr.Error())
			}
			if !strings.Contains(out, "v0.0.3-pre-release-21") || !strings.Contains(out, tc.issue) {
				t.Fatalf("deferred stub %q guidance %q must cite v0.0.3-pre-release-21 and %s", tc.name, out, tc.issue)
			}
			if strings.Contains(out, "Run the core binary instead") {
				t.Fatalf("deferred stub %q guidance %q must not falsely point at core main", tc.name, out)
			}
		})
	}
}

// TestRestoredExtractCommandsAreRealNotStubs pins that restored EXTRACT
// families are real registered commands rather than E3 stubs.
func TestRestoredExtractCommandsAreRealNotStubs(t *testing.T) {
	for _, args := range [][]string{
		{"demo"},
		{"demo", "up"},
		{"demo", "down"},
		{"demo", "status"},
		{"demo-benchmark"},
		{"vuln-scan"},
		{"vuln-scan", "repo"},
		{"vuln-scan", "provider-parity"},
		{"scan"},
		{"first-run"},
		{"first-run", "report"},
		{"first-run-benchmark"},
		{"hosted-setup"},
		{"hosted-onboard"},
		{"assistant"},
		{"assistant", "install"},
		{"assistant", "status"},
		{"assistant", "uninstall"},
		{"assistant", "hook"},
		{"assistant", "hook", "preflight"},
		{"evidence"},
		{"evidence", "bundle"},
		{"evidence", "bundle", "export"},
		{"evidence", "bundle", "validate"},
		{"evidence-packet-dogfood"},
		{"investigation"},
		{"investigation", "export"},
		{"competitive-parity"},
		{"competitive-parity", "validate"},
	} {
		t.Run(strings.Join(args, "-"), func(t *testing.T) {
			cmd, _, err := rootCmd.Find(args)
			if err != nil {
				t.Fatalf("find %v: %v", args, err)
			}
			if cmd == nil || cmd.Name() != args[len(args)-1] {
				t.Fatalf("command %v not registered", args)
			}
			if strings.HasPrefix(cmd.Short, "STUB:") {
				t.Fatalf("command %v is still registered as a STUB: %q", args, cmd.Short)
			}
		})
	}
}

// TestTier1CommandsRegistered pins the Tier-1 population scope: every
// pure-remote/mechanical family from the population-scope verdict is a
// real command in the destination tree.
func TestTier1CommandsRegistered(t *testing.T) {
	tier1 := []string{
		"analyze", "find", "query", "list", "ls", "stats",
		"index-status", "index", "i", "change", "map", "trace",
		"freshness", "playbooks", "ecosystem", "neo4j", "n",
		"version", "help",
	}
	for _, name := range tier1 {
		t.Run(name, func(t *testing.T) {
			cmd, _, err := rootCmd.Find([]string{name})
			if err != nil {
				t.Fatalf("find %q: %v", name, err)
			}
			if cmd == nil {
				t.Fatalf("Tier-1 command %q not registered", name)
			}
		})
	}
}

// TestTier3CommandsRegistered pins the Tier-3 population scope: doctor and
// workspace are real commands in the destination tree, with workspace's
// retained/watcher and removed children resolving underneath it.
func TestTier3CommandsRegistered(t *testing.T) {
	for _, args := range [][]string{
		{"doctor"},
		{"workspace"},
		{"workspace", "status"},
		{"workspace", "watch"},
		{"workspace", "plan"},
		{"workspace", "sync"},
		{"workspace", "index"},
	} {
		t.Run(strings.Join(args, "-"), func(t *testing.T) {
			cmd, _, err := rootCmd.Find(args)
			if err != nil {
				t.Fatalf("find %v: %v", args, err)
			}
			if cmd == nil || cmd.Name() != args[len(args)-1] {
				t.Fatalf("Tier-3 command %v not registered", args)
			}
		})
	}
}

// TestRuntimeLaunchersStayOut pins the inventory boundary: RUNTIME
// launchers follow their runtime repos and are not registered here.
func TestRuntimeLaunchersStayOut(t *testing.T) {
	for _, name := range []string{"api", "serve", "local-host"} {
		t.Run(name, func(t *testing.T) {
			cmd, _, err := rootCmd.Find([]string{name})
			if err == nil && cmd != nil && cmd.Name() == name {
				t.Fatalf("RUNTIME launcher %q must not be registered", name)
			}
		})
	}
}
