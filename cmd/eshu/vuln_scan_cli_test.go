// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/eshu-hq/eshu-cli/internal/cli/scan"
	"github.com/eshu-hq/eshu-cli/internal/cli/vulnscan"
)

func newTestVulnScanRepoCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "repo", RunE: runVulnScanRepo}
	addVulnScanRepoFlags(cmd)
	addRemoteFlags(cmd)
	return cmd
}

func newTestVulnScanParityCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "provider-parity", RunE: runVulnScanProviderParity}
	addVulnScanProviderParityFlags(cmd)
	addRemoteFlags(cmd)
	return cmd
}

func TestVulnScanRepo_FailsClosedWithoutConfiguredServiceURLOrCoreBinary(t *testing.T) {
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_LOCAL_HOST_BIN", "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ESHU_HOME", t.TempDir())

	repoDir := t.TempDir()
	cmd := newTestVulnScanRepoCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := runVulnScanRepo(cmd, []string{repoDir})
	if err == nil {
		t.Fatal("expected fail-closed error when no service URL and no core binary are available")
	}
	msg := err.Error()
	for _, want := range []string{"--service-url", "ESHU_SERVICE_URL", "ESHU_LOCAL_HOST_BIN", "local-host/v1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestVulnScanRepo_FlagValidationErrors(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	repoDir := t.TempDir()

	cases := []struct {
		name  string
		flags map[string]string
		want  string
	}{
		{"limit zero", map[string]string{"limit": "0"}, "--limit must be greater than 0"},
		{"limit over 200", map[string]string{"limit": "201"}, "--limit must be 200 or lower"},
		{"bad export", map[string]string{"export": "csv"}, "unsupported --export"},
		{"json with export", map[string]string{"export": "sarif", "json": "true"}, "--json cannot be combined with --export"},
		{"zero timeout", map[string]string{"timeout": "0s"}, "timeout must be greater than zero"},
		{"zero poll", map[string]string{"poll-interval": "0s"}, "poll-interval must be greater than zero"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newTestVulnScanRepoCmd()
			for k, v := range tc.flags {
				if err := cmd.Flags().Set(k, v); err != nil {
					t.Fatalf("set %s=%s: %v", k, v, err)
				}
			}
			err := runVulnScanRepo(cmd, []string{repoDir})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestVulnScanRepo_ConfiguredServiceWorkflowJSONSARIFVEXAndClean(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	repoDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	absRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		absRepo = repoDir
	}

	findingsPayload := `{"data":{"findings":[{"finding_id":"finding-1","advisory_id":"GHSA-1111","cve_id":"CVE-2026-0001","ecosystem":"npm","package_name":"ws","package_id":"npm://registry.npmjs.org/ws","observed_version":"7.4.0","fixed_version":"7.4.6","impact_status":"affected_exact","repository_id":"repo-local"}],"count":1,"limit":25,"truncated":false,"readiness":{"readiness_state":"ready_with_findings","target_scope":{"repository_id":"repo-local"},"evidence_sources":[{"family":"package.consumption","fact_count":2,"freshness":"fresh"},{"family":"package.registry","fact_count":1,"freshness":"fresh"},{"family":"vulnerability.advisory","fact_count":80,"freshness":"fresh"}],"source_snapshots":[{"source":"osv","ecosystem":"npm","freshness":"fresh","complete":true}],"freshness":"fresh","counts":{"findings_returned":1,"evidence_facts_total":83}}},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`
	cleanPayload := `{"data":{"findings":[],"count":0,"limit":25,"truncated":false,"readiness":{"readiness_state":"ready_zero_findings","target_scope":{"repository_id":"repo-local"},"evidence_sources":[{"family":"package.consumption","fact_count":2,"freshness":"fresh"},{"family":"package.registry","fact_count":1,"freshness":"fresh"},{"family":"vulnerability.advisory","fact_count":80,"freshness":"fresh"}],"source_snapshots":[{"source":"osv","ecosystem":"npm","freshness":"fresh","complete":true}],"freshness":"fresh","counts":{"findings_returned":0,"evidence_facts_total":83}}},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`
	currentPayload := findingsPayload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v0/status/pipeline":
			_, _ = w.Write([]byte(`{"health":{"state":"healthy"},"queue":{"outstanding":0},"generation_history":{"completed":1}}`))
		case "/api/v0/repositories":
			_, _ = w.Write([]byte(`{"count":1,"repositories":[{"id":"repo-local","name":"local","path":"` + absRepo + `","local_path":"` + absRepo + `"}]}`))
		case "/api/v0/supply-chain/impact/findings":
			_, _ = w.Write([]byte(currentPayload))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origRuntime := scanRuntimeFor
	t.Cleanup(func() { scanRuntimeFor = origRuntime })
	scanRuntimeFor = func(client *APIClient) scan.Runtime {
		rt := defaultScanRuntime(client)
		rt.LookPath = func(string) (string, error) { return "/bin/eshu-bootstrap-index", nil }
		rt.RunBootstrap = func(context.Context, string, []string, []string, io.Writer, io.Writer) error { return nil }
		return rt
	}

	// 1. JSON with findings -> exit code 3.
	cmd := newTestVulnScanRepoCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	_ = cmd.Flags().Set("service-url", srv.URL)
	_ = cmd.Flags().Set("json", "true")
	_ = cmd.Flags().Set("limit", "25")
	_ = cmd.Flags().Set("discovery-report", filepath.Join(t.TempDir(), "disc.json"))
	err = runVulnScanRepo(cmd, []string{repoDir})
	var coded interface{ ExitCode() int }
	if !errors.As(err, &coded) || coded.ExitCode() != 3 {
		t.Fatalf("expected exit code 3, got %v", err)
	}
	var env map[string]any
	if decErr := json.Unmarshal(out.Bytes(), &env); decErr != nil {
		t.Fatalf("decode JSON envelope: %v", decErr)
	}

	// 2. SARIF export with findings -> exit code 3 and valid SARIF JSON.
	sarifCmd := newTestVulnScanRepoCmd()
	var sarifOut bytes.Buffer
	sarifCmd.SetOut(&sarifOut)
	sarifCmd.SetErr(io.Discard)
	_ = sarifCmd.Flags().Set("service-url", srv.URL)
	_ = sarifCmd.Flags().Set("export", vulnscan.ExportFormatSARIF)
	err = runVulnScanRepo(sarifCmd, []string{repoDir})
	if !errors.As(err, &coded) || coded.ExitCode() != 3 {
		t.Fatalf("sarif expected exit code 3, got %v", err)
	}
	if !strings.Contains(sarifOut.String(), `"version": "2.1.0"`) {
		t.Fatalf("sarif output missing version 2.1.0: %s", sarifOut.String())
	}

	// 3. VEX export with findings -> exit code 3 and valid VEX JSON.
	vexCmd := newTestVulnScanRepoCmd()
	var vexOut bytes.Buffer
	vexCmd.SetOut(&vexOut)
	vexCmd.SetErr(io.Discard)
	_ = vexCmd.Flags().Set("service-url", srv.URL)
	_ = vexCmd.Flags().Set("export", vulnscan.ExportFormatVEX)
	err = runVulnScanRepo(vexCmd, []string{repoDir})
	if !errors.As(err, &coded) || coded.ExitCode() != 3 {
		t.Fatalf("vex expected exit code 3, got %v", err)
	}
	if !strings.Contains(vexOut.String(), `"statements"`) {
		t.Fatalf("vex output missing statements: %s", vexOut.String())
	}

	// 4. Clean ready_zero_findings via ESHU_SERVICE_URL env -> nil error.
	currentPayload = cleanPayload
	t.Setenv("ESHU_SERVICE_URL", srv.URL)
	cleanCmd := newTestVulnScanRepoCmd()
	var cleanOut bytes.Buffer
	cleanCmd.SetOut(&cleanOut)
	cleanCmd.SetErr(io.Discard)
	if err := runVulnScanRepo(cleanCmd, []string{repoDir}); err != nil {
		t.Fatalf("clean ready_zero_findings returned err: %v", err)
	}
}

func TestVulnScanProviderParity_JSONHumanAndErrors(t *testing.T) {
	tmp := t.TempDir()
	allowlistPath := filepath.Join(tmp, "allowlist.json")
	if err := os.WriteFile(allowlistPath, []byte(`{"repositories":[{"provider_repository":"acme/app","eshu_repository_id":"repo-acme"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	alertsPath := filepath.Join(tmp, "alerts.json")
	if err := os.WriteFile(alertsPath, []byte(`{"alerts":[{"repository":"acme/app","provider_id":"a1","advisory_id":"GHSA-1111","cve_id":"CVE-2026-0001","ecosystem":"npm","package_name":"pkg","package_id":"npm:pkg","status":"open","required_evidence":["dependency","advisory"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"findings":[{"finding_id":"f1","advisory_id":"GHSA-1111","cve_id":"CVE-2026-0001","ecosystem":"npm","package_name":"pkg","package_id":"npm:pkg","impact_status":"affected_exact","repository_id":"repo-acme"}],"count":1,"limit":50,"truncated":false,"readiness":{"readiness_state":"ready_with_findings","freshness":"fresh","evidence_sources":[{"family":"package.consumption","fact_count":1,"freshness":"fresh"},{"family":"vulnerability.advisory","fact_count":1,"freshness":"fresh"}]}},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`))
	}))
	defer srv.Close()

	// JSON mode.
	cmd := newTestVulnScanParityCmd()
	var jsonOut bytes.Buffer
	cmd.SetOut(&jsonOut)
	cmd.SetErr(io.Discard)
	_ = cmd.Flags().Set("service-url", srv.URL)
	_ = cmd.Flags().Set("allowlist-file", allowlistPath)
	_ = cmd.Flags().Set("provider-alerts-file", alertsPath)
	_ = cmd.Flags().Set("supported-ecosystem", "npm")
	_ = cmd.Flags().Set("json", "true")
	if err := runVulnScanProviderParity(cmd, nil); err != nil {
		t.Fatalf("provider-parity --json: %v", err)
	}
	if !strings.Contains(jsonOut.String(), `"matched"`) {
		t.Fatalf("unexpected json output: %s", jsonOut.String())
	}

	// Human summary mode.
	humanCmd := newTestVulnScanParityCmd()
	var humanOut bytes.Buffer
	humanCmd.SetOut(&humanOut)
	humanCmd.SetErr(io.Discard)
	_ = humanCmd.Flags().Set("service-url", srv.URL)
	_ = humanCmd.Flags().Set("allowlist-file", allowlistPath)
	_ = humanCmd.Flags().Set("provider-alerts-file", alertsPath)
	if err := runVulnScanProviderParity(humanCmd, nil); err != nil {
		t.Fatalf("provider-parity human: %v", err)
	}
	if !strings.Contains(humanOut.String(), "Provider parity:") {
		t.Fatalf("unexpected human summary: %s", humanOut.String())
	}

	// Missing allowlist flag -> exit code 2.
	noFlagCmd := newTestVulnScanParityCmd()
	if err := runVulnScanProviderParity(noFlagCmd, nil); err == nil || !strings.Contains(err.Error(), "--allowlist-file is required") {
		t.Fatalf("expected missing allowlist error, got %v", err)
	}

	// Bad limit -> exit code 2.
	badLimitCmd := newTestVulnScanParityCmd()
	_ = badLimitCmd.Flags().Set("allowlist-file", allowlistPath)
	_ = badLimitCmd.Flags().Set("limit", "0")
	if err := runVulnScanProviderParity(badLimitCmd, nil); err == nil || !strings.Contains(err.Error(), "--limit must be between 1 and 200") {
		t.Fatalf("expected limit error, got %v", err)
	}

	// Missing allowlist file on disk with --json writes error envelope and returns error.
	missCmd := newTestVulnScanParityCmd()
	var missOut bytes.Buffer
	missCmd.SetOut(&missOut)
	_ = missCmd.Flags().Set("allowlist-file", filepath.Join(tmp, "missing.json"))
	_ = missCmd.Flags().Set("json", "true")
	if err := runVulnScanProviderParity(missCmd, nil); err == nil {
		t.Fatal("expected error for missing allowlist file")
	}
	if !strings.Contains(missOut.String(), `"error"`) {
		t.Fatalf("expected error envelope, got %s", missOut.String())
	}

	// Unsupported provider returns error.
	badProvCmd := newTestVulnScanParityCmd()
	badProvCmd.SetOut(&bytes.Buffer{})
	_ = badProvCmd.Flags().Set("allowlist-file", allowlistPath)
	_ = badProvCmd.Flags().Set("provider", "unknown-provider")
	if err := runVulnScanProviderParity(badProvCmd, nil); err == nil {
		t.Fatal("expected unsupported provider error")
	}

	// providerTokenFromEnv covers explicit env, default GITHUB_TOKEN, and GH_TOKEN fallback.
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "gh-fallback-val")
	if got := providerTokenFromEnv(""); got != "gh-fallback-val" {
		t.Fatalf("GH_TOKEN fallback = %q", got)
	}
	t.Setenv("CUSTOM_PROV_TOK", "custom-val")
	if got := providerTokenFromEnv("CUSTOM_PROV_TOK"); got != "custom-val" {
		t.Fatalf("explicit token = %q", got)
	}
	if got := providerTokenFromEnv("UNSET_PROV_TOK"); got != "" {
		t.Fatalf("unset explicit token = %q, want empty", got)
	}
}

func TestRunScanBootstrap_ExecutesChild(t *testing.T) {
	script := filepath.Join(t.TempDir(), "fake-bootstrap.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho bootstrap-ran\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runScanBootstrap(context.Background(), script, []string{script}, os.Environ(), &stdout, &stderr); err != nil {
		t.Fatalf("runScanBootstrap: %v", err)
	}
	if !strings.Contains(stdout.String(), "bootstrap-ran") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}
