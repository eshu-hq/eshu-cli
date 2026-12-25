// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func newFakeHostedServer(t *testing.T, readyCode int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/readyz":
			w.WriteHeader(readyCode)
			_, _ = w.Write([]byte(`{"status":"ready"}`))
		case "/api/v0/status/pipeline":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"health":{"state":"healthy"},"queue":{},"generation_history":{"completed":1}}`))
		case "/api/v0/repositories":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"repositories":[{"id":"r1","name":"payments","repo_slug":"acme/payments","path":"/repos/payments"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func findRootSubcmd(t *testing.T, name string) *cobra.Command {
	t.Helper()
	cmd, _, err := rootCmd.Find([]string{name})
	if err != nil || cmd == nil || cmd.Name() != name {
		t.Fatalf("find %q: cmd=%v err=%v", name, cmd, err)
	}
	return cmd
}

func TestRunHostedSetupEndToEnd(t *testing.T) {
	lockCommandTree(t)

	srv := newFakeHostedServer(t, http.StatusOK)
	cmd := findRootSubcmd(t, "hosted-setup")

	for _, tc := range []struct {
		name     string
		jsonFlag string
		wantSub  string
	}{
		{"human", "false", "Hosted connection ready"},
		{"json", "true", `"query_answered": true`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&bytes.Buffer{})
			t.Cleanup(func() {
				cmd.SetOut(nil)
				cmd.SetErr(nil)
				_ = cmd.Flags().Set("service-url", "")
				_ = cmd.Flags().Set("json", "false")
				_ = cmd.Flags().Set("platform", "")
				_ = cmd.Flags().Set("repository", "")
			})
			_ = cmd.Flags().Set("service-url", srv.URL)
			_ = cmd.Flags().Set("json", tc.jsonFlag)
			_ = cmd.Flags().Set("platform", "claude")
			_ = cmd.Flags().Set("repository", "acme/payments")

			if err := runHostedSetup(cmd, nil); err != nil {
				t.Fatalf("runHostedSetup(%s): %v\nout=%s", tc.name, err, out.String())
			}
			if !strings.Contains(out.String(), tc.wantSub) {
				t.Fatalf("output missing %q:\n%s", tc.wantSub, out.String())
			}
		})
	}
}

func TestRunHostedSetupFailureReturnsErrorAndEnvelope(t *testing.T) {
	lockCommandTree(t)

	srv := newFakeHostedServer(t, http.StatusUnauthorized)
	cmd := findRootSubcmd(t, "hosted-setup")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	t.Cleanup(func() {
		cmd.SetOut(nil)
		cmd.SetErr(nil)
		_ = cmd.Flags().Set("service-url", "")
		_ = cmd.Flags().Set("json", "false")
	})
	_ = cmd.Flags().Set("service-url", srv.URL)
	_ = cmd.Flags().Set("json", "true")

	err := runHostedSetup(cmd, nil)
	if err == nil {
		t.Fatal("runHostedSetup with 401 /readyz returned nil error, want auth failure")
	}
	var env map[string]any
	if decErr := json.Unmarshal(out.Bytes(), &env); decErr != nil {
		t.Fatalf("decode JSON envelope: %v\nout=%s", decErr, out.String())
	}
	if env["error"] == nil {
		t.Fatalf("expected error field in envelope, got %v", env)
	}
}

func TestRunHostedOnboardEndToEndAndArtifactWrite(t *testing.T) {
	lockCommandTree(t)

	srv := newFakeHostedServer(t, http.StatusOK)
	cmd := findRootSubcmd(t, "hosted-onboard")
	outFile := filepath.Join(t.TempDir(), "onboard.md")

	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	t.Cleanup(func() {
		cmd.SetOut(nil)
		cmd.SetErr(nil)
		_ = cmd.Flags().Set("service-url", "")
		_ = cmd.Flags().Set("team", "")
		_ = cmd.Flags().Set("out", "")
		_ = cmd.Flags().Set("format", "md")
		_ = cmd.Flags().Set("json", "false")
		_ = cmd.Flags().Set("platform", "")
		_ = cmd.Flags().Set("confirm-broad", "false")
	})
	_ = cmd.Flags().Set("service-url", srv.URL)
	_ = cmd.Flags().Set("team", "payments")
	_ = cmd.Flags().Set("repo", "acme/payments")
	_ = cmd.Flags().Set("platform", "claude")
	_ = cmd.Flags().Set("out", outFile)
	_ = cmd.Flags().Set("format", "md")
	_ = cmd.Flags().Set("json", "true")

	if err := runHostedOnboard(cmd, nil); err != nil {
		t.Fatalf("runHostedOnboard: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "wrote hosted onboarding artifact") {
		t.Fatalf("stderr missing write notice: %q", stderr.String())
	}
	if _, err := os.Stat(outFile); err != nil {
		t.Fatalf("artifact file missing: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("decode JSON artifact: %v\nout=%s", err, stdout.String())
	}
	if decoded["team"] != "payments" {
		t.Fatalf("team = %v, want payments", decoded["team"])
	}

	// Also cover human rendering branch.
	stdout.Reset()
	_ = cmd.Flags().Set("out", "")
	_ = cmd.Flags().Set("json", "false")
	if err := runHostedOnboard(cmd, nil); err != nil {
		t.Fatalf("runHostedOnboard human: %v", err)
	}
	if !strings.Contains(stdout.String(), "payments") {
		t.Fatalf("human output missing team name:\n%s", stdout.String())
	}
}
