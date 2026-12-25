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
)

func TestRunFirstRunReusesIndexedRepositoryAndEmitsEvidence(t *testing.T) {
	lockCommandTree(t)

	repoDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	canonicalRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		canonicalRepo = repoDir
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/v0/status/pipeline":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"health":{"state":"healthy"},"queue":{},"generation_history":{"completed":1}}`))
		case "/api/v0/repositories":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []map[string]any{
					{"id": "repo-1", "name": filepath.Base(canonicalRepo), "path": canonicalRepo, "local_path": canonicalRepo},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	cmd := findRootSubcmd(t, "first-run")
	reportFile := filepath.Join(t.TempDir(), "first-run-evidence.md")

	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	t.Cleanup(func() {
		cmd.SetOut(nil)
		cmd.SetErr(nil)
		_ = cmd.Flags().Set("service-url", "")
		_ = cmd.Flags().Set("json", "false")
		_ = cmd.Flags().Set("no-start", "false")
		_ = cmd.Flags().Set("timeout", "15m")
		_ = cmd.Flags().Set("poll-interval", "3s")
		_ = cmd.Flags().Set("report", "false")
		_ = cmd.Flags().Set("report-format", "md")
		_ = cmd.Flags().Set("report-out", "")
	})
	_ = cmd.Flags().Set("service-url", srv.URL)
	_ = cmd.Flags().Set("no-start", "true")
	_ = cmd.Flags().Set("report", "true")
	_ = cmd.Flags().Set("report-format", "md")
	_ = cmd.Flags().Set("report-out", reportFile)

	if err := runFirstRun(cmd, []string{repoDir}); err != nil {
		t.Fatalf("runFirstRun: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(reportFile); err != nil {
		t.Fatalf("evidence report file missing: %v", err)
	}
	if !strings.Contains(stderr.String(), "wrote first-run evidence") {
		t.Fatalf("stderr missing report notice: %q", stderr.String())
	}

	// Cover flag validation error paths.
	_ = cmd.Flags().Set("timeout", "0s")
	if err := runFirstRun(cmd, []string{repoDir}); err == nil {
		t.Fatal("expected error for zero --timeout")
	}
	_ = cmd.Flags().Set("timeout", "1m")
	_ = cmd.Flags().Set("poll-interval", "0s")
	if err := runFirstRun(cmd, []string{repoDir}); err == nil {
		t.Fatal("expected error for zero --poll-interval")
	}
	_ = cmd.Flags().Set("poll-interval", "1s")
	_ = cmd.Flags().Set("report-format", "yaml")
	if err := runFirstRun(cmd, []string{repoDir}); err == nil {
		t.Fatal("expected error for unsupported --report-format")
	}
}

func TestFirstRunReportSubcommandReadsFileAndWritesOutputFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "env.json")
	outPath := filepath.Join(dir, "report.json")
	if err := os.WriteFile(inPath, []byte(marshalFirstRunEnvelope(t, successFirstRunResult())), 0o600); err != nil {
		t.Fatalf("write envelope: %v", err)
	}

	cmd := newFirstRunReportCmd()
	var stderr bytes.Buffer
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--from", inPath, "--format", "json", "--out", outPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(stderr.String(), "wrote first-run evidence") {
		t.Fatalf("stderr missing notice: %q", stderr.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output report missing: %v", err)
	}
}
