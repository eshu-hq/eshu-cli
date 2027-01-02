// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// newTestWorkspaceCommand builds a fresh workspace command for a test run.
// Fresh instances (not the shared rootCmd tree) keep flag state isolated
// between tests; registration on the shared tree is pinned separately by
// TestTier3CommandsRegistered.
func newTestWorkspaceCommand() (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	cmd := newWorkspaceCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(""))
	return cmd, &stdout, &stderr
}

func findWorkspaceSub(t *testing.T, cmd *cobra.Command, name string) *cobra.Command {
	t.Helper()
	for _, sub := range cmd.Commands() {
		if sub.Name() == name {
			sub.SetOut(cmd.OutOrStdout())
			sub.SetErr(cmd.ErrOrStderr())
			return sub
		}
	}
	t.Fatalf("workspace subcommand %q not registered", name)
	return nil
}

// TestWorkspaceStatusGetsPipeline pins the Tier-3 workspace status thin
// client: it GETs /api/v0/status/pipeline and prints the decoded body.
func TestWorkspaceStatusGetsPipeline(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"pipeline":"ok"},"truth":{},"error":null}`))
	}))
	defer srv.Close()

	cmd, _, _ := newTestWorkspaceCommand()
	status := findWorkspaceSub(t, cmd, "status")
	t.Setenv("ESHU_SERVICE_URL", srv.URL)
	if err := status.RunE(status, []string{}); err != nil {
		t.Fatalf("workspace status RunE: %v", err)
	}
	if gotPath != "/api/v0/status/pipeline" {
		t.Fatalf("workspace status requested %q, want /api/v0/status/pipeline", gotPath)
	}
	// printJSON renders to process stdout (same as core); the byte shape
	// is pinned by the core-vs-dest parity goldens, not here.
}

// TestWorkspaceStatusHonorsRemoteFlags is a regression test proving
// `eshu workspace status` honors --service-url, --api-key, and --profile
// via apiClientFromCmd(cmd) instead of ignoring flags with apiClient().
func TestWorkspaceStatusHonorsRemoteFlags(t *testing.T) {
	t.Run("service-url and api-key flags override env", func(t *testing.T) {
		var gotPath, gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"pipeline":"ok"},"truth":{},"error":null}`))
		}))
		defer srv.Close()

		t.Setenv("ESHU_HOME", t.TempDir())
		t.Setenv("ESHU_SERVICE_URL", "http://127.0.0.1:1")
		t.Setenv("ESHU_API_KEY", "")

		flagToken := "ws-flag-token-value"
		cmd, _, _ := newTestWorkspaceCommand()
		status := findWorkspaceSub(t, cmd, "status")
		setCmdFlags(t, status, map[string]string{
			"service-url": srv.URL,
			"api-key":     flagToken,
		})
		if err := status.RunE(status, []string{}); err != nil {
			t.Fatalf("workspace status with flags RunE: %v", err)
		}
		if gotPath != "/api/v0/status/pipeline" {
			t.Fatalf("workspace status path = %q, want /api/v0/status/pipeline", gotPath)
		}
		if gotAuth != "Bearer "+flagToken {
			t.Fatalf("workspace status Authorization = %q, want Bearer header from --api-key", gotAuth)
		}
	})

	t.Run("profile flag selects named profile config", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"pipeline":"ok"},"truth":{},"error":null}`))
		}))
		defer srv.Close()

		home := t.TempDir()
		t.Setenv("ESHU_HOME", home)
		t.Setenv("ESHU_SERVICE_URL", "")
		t.Setenv("ESHU_API_KEY", "")

		profileToken := "ws-profile-token-value"
		cfgContent := "ESHU_SERVICE_URL=http://127.0.0.1:1\n" +
			"ESHU_SERVICE_URL_STAGING=" + srv.URL + "\n" +
			"ESHU_API_KEY_STAGING=" + profileToken + "\n"
		if err := os.WriteFile(filepath.Join(home, ".env"), []byte(cfgContent), 0o600); err != nil {
			t.Fatalf("write .env: %v", err)
		}

		cmd, _, _ := newTestWorkspaceCommand()
		status := findWorkspaceSub(t, cmd, "status")
		setCmdFlags(t, status, map[string]string{
			"profile": "staging",
		})
		if err := status.RunE(status, []string{}); err != nil {
			t.Fatalf("workspace status with --profile RunE: %v", err)
		}
		if gotAuth != "Bearer "+profileToken {
			t.Fatalf("workspace status Authorization = %q, want Bearer header from --profile", gotAuth)
		}
	})
}

// TestWorkspaceRemovedSubcommandsStayRemoved pins the Tier-3 workspace
// boundary: plan, sync, and index keep the removed-command error contract,
// and watch keeps retained-lifecycle guidance instead of running a local
// watcher the destination does not own.
func TestWorkspaceRemovedSubcommandsStayRemoved(t *testing.T) {
	for _, name := range []string{"plan", "sync", "index", "watch"} {
		t.Run(name, func(t *testing.T) {
			cmd, _, _ := newTestWorkspaceCommand()
			sub := findWorkspaceSub(t, cmd, name)
			var args []string
			if name != "status" {
				args = []string{"some-path"}
			}
			err := sub.RunE(sub, args)
			if err == nil {
				t.Fatalf("workspace %s returned nil error, want removed/retained guidance", name)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "removed") &&
				!strings.Contains(strings.ToLower(err.Error()), "core eshu binary") {
				t.Fatalf("workspace %s error %q names neither the removal contract nor the core binary", name, err.Error())
			}
		})
	}
}
