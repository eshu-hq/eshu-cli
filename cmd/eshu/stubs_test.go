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

// TestCoreRetainedStubsPointAtCompanions pins the RETAIN stub class:
// admin redirects to the eshu-admin Postgres ops CLI, and graph/watch/w
// note the retired embedded-Postgres local mode, pointing at eshu local
// (SQLite code graph) or eshu demo up (Docker Compose).
func TestCoreRetainedStubsPointAtCompanions(t *testing.T) {
	cases := map[string][]string{
		"admin": {"eshu-admin"},
		"graph": {"eshu local", "eshu demo up", "retired"},
		"watch": {"eshu local", "eshu demo up", "retired"},
		"w":     {"eshu local", "eshu demo up", "retired"},
	}
	for name, wants := range cases {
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
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Fatalf("core stub %q guidance %q missing %q", name, out, want)
				}
			}
			if strings.Contains(out, "core eshu binary") {
				t.Fatalf("core stub %q guidance %q must not point at core binary", name, out)
			}
		})
	}
}

// TestNoDeferredExtractStubsRemain pins that only the four core-retained RETAIN
// families (graph, watch, w, admin) remain registered as STUB commands; every
// EXTRACT family is now a real command in eshu-cli.
func TestNoDeferredExtractStubsRemain(t *testing.T) {
	coreRetained := map[string]bool{
		"graph": true,
		"watch": true,
		"w":     true,
		"admin": true,
	}
	for _, cmd := range rootCmd.Commands() {
		if strings.HasPrefix(cmd.Short, "STUB:") && !coreRetained[cmd.Name()] {
			t.Fatalf("unexpected non-core STUB command %q: %q", cmd.Name(), cmd.Short)
		}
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
		{"docs"},
		{"docs", "verify"},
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
