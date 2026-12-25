// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/eshu-hq/eshu-cli/internal/cli/docsverify"
)

func TestDocsVerifyMergesCoreAndCLICommandsAndEndpoints(t *testing.T) {
	lockCommandTree(t)
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_API_KEY", "")
	t.Setenv("ESHU_DOCS_TRUTH_FILE", "")

	dir := t.TempDir()
	docPath := filepath.Join(dir, "guide.md")
	content := strings.Join([]string{
		"# CLI + Core Surface",
		"Core commands: `eshu mcp start`, `eshu graph start`, `eshu admin facts list`, `eshu index .`",
		"CLI commands: `eshu mcp setup`, `eshu demo up`, `eshu vuln-scan repo`, `eshu docs verify .`",
		"Endpoints: `POST /mcp`, `GET /api/v0/status/pipeline`, `GET /health`",
		"Env: `ESHU_SERVICE_URL`",
	}, "\n") + "\n"
	if err := os.WriteFile(docPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write guide.md: %v", err)
	}

	cmd := newDocsVerifyCommandWithDeps(docsverify.Deps{
		CommandTruth: func() []docsverify.CommandTruth { return commandTruthFromCobra(rootCmd) },
		Now:          func() time.Time { return time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC) },
	})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{docPath, "--json"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("docs verify valid doc failed: %v\noutput:\n%s", err, out.String())
	}

	var env docsverify.Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal json envelope: %v\nraw:\n%s", err, out.String())
	}
	if env.Error != nil {
		t.Fatalf("expected nil envelope error, got %+v", env.Error)
	}
	if env.Truth["capability"] != "documentation.verify" {
		t.Fatalf("truth.capability = %v, want documentation.verify", env.Truth["capability"])
	}
	if env.Data.Summary.Contradicted != 0 {
		t.Fatalf("contradicted = %d, want 0; findings=%+v", env.Data.Summary.Contradicted, env.Data.Findings)
	}
	if env.Data.Summary.Valid < 12 {
		t.Fatalf("valid = %d, want >= 12", env.Data.Summary.Valid)
	}
}

func TestDocsVerifyContradictionsReturnExitOneInTextAndJSON(t *testing.T) {
	lockCommandTree(t)
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_API_KEY", "")
	t.Setenv("ESHU_DOCS_TRUTH_FILE", "")

	dir := t.TempDir()
	docPath := filepath.Join(dir, "bad.md")
	content := "Bad cmd: `eshu bogus-cmd`\nBad route: `GET /api/v0/does-not-exist`\n"
	if err := os.WriteFile(docPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write bad.md: %v", err)
	}

	// Text mode
	textCmd := newDocsVerifyCommand()
	var textOut bytes.Buffer
	textCmd.SetOut(&textOut)
	textCmd.SetArgs([]string{docPath})
	err := textCmd.Execute()
	assertExitCode(t, err, 1)
	if !strings.Contains(textOut.String(), "Docs verify: documents=1 claims=2 valid=0 contradicted=2") {
		t.Fatalf("unexpected text output:\n%s", textOut.String())
	}
	if !strings.Contains(textOut.String(), "- contradicted cli_command bogus-cmd\n") {
		t.Fatalf("missing bogus-cmd line in text output:\n%s", textOut.String())
	}

	// JSON mode
	jsonCmd := newDocsVerifyCommand()
	var jsonOut bytes.Buffer
	jsonCmd.SetOut(&jsonOut)
	jsonCmd.SetArgs([]string{docPath, "--json"})
	err = jsonCmd.Execute()
	assertExitCode(t, err, 1)
	var env docsverify.Envelope
	if uerr := json.Unmarshal(jsonOut.Bytes(), &env); uerr != nil {
		t.Fatalf("unmarshal json output: %v", uerr)
	}
	if env.Error == nil || env.Error.Code != "documentation_verification_failed" {
		t.Fatalf("expected error block in failing JSON envelope, got %+v", env.Error)
	}
	if env.Data.Summary.Contradicted != 2 {
		t.Fatalf("contradicted = %d, want 2", env.Data.Summary.Contradicted)
	}

	// Explicit empty --fail-on succeeds even with contradictions.
	inspectCmd := newDocsVerifyCommand()
	var inspectOut bytes.Buffer
	inspectCmd.SetOut(&inspectOut)
	inspectCmd.SetArgs([]string{docPath, "--fail-on", ""})
	if err := inspectCmd.Execute(); err != nil {
		t.Fatalf("--fail-on \"\" should exit 0, got %v", err)
	}

	// Mixed-case --fail-on is normalized and still fails on contradictions.
	caseCmd := newDocsVerifyCommand()
	var caseOut bytes.Buffer
	caseCmd.SetOut(&caseOut)
	caseCmd.SetArgs([]string{docPath, "--fail-on", "Contradicted"})
	assertExitCode(t, caseCmd.Execute(), 1)
}

func TestDocsVerifyPersistFailsClosed(t *testing.T) {
	lockCommandTree(t)

	cmd := newDocsVerifyCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--persist"})
	err := cmd.Execute()
	assertExitCode(t, err, 2)
	if !strings.Contains(err.Error(), "Postgres") || !strings.Contains(err.Error(), "core-internal") {
		t.Fatalf("unexpected --persist error: %v", err)
	}
}

func TestDocsVerifyTruthFileFlagAndEnvOverride(t *testing.T) {
	lockCommandTree(t)
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_API_KEY", "")

	dir := t.TempDir()
	docPath := filepath.Join(dir, "custom.md")
	if err := os.WriteFile(docPath, []byte("`eshu custom-surface` and `GET /api/v0/custom-surface`\n"), 0o600); err != nil {
		t.Fatalf("write custom.md: %v", err)
	}
	truthPath := filepath.Join(dir, "truth.json")
	truthJSON := `{
  "schema_version": "docs-truth-surface.v1",
  "core_commands": [{"path": ["custom-surface"], "allows_args": false}],
  "http_endpoints": [{"method": "GET", "path": "/api/v0/custom-surface"}]
}`
	if err := os.WriteFile(truthPath, []byte(truthJSON), 0o600); err != nil {
		t.Fatalf("write truth.json: %v", err)
	}

	// Via --truth-file flag
	cmd := newDocsVerifyCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{docPath, "--truth-file", truthPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("--truth-file verify failed: %v\n%s", err, out.String())
	}

	// Via ESHU_DOCS_TRUTH_FILE env
	t.Setenv("ESHU_DOCS_TRUTH_FILE", truthPath)
	envCmd := newDocsVerifyCommand()
	var envOut bytes.Buffer
	envCmd.SetOut(&envOut)
	envCmd.SetArgs([]string{docPath})
	if err := envCmd.Execute(); err != nil {
		t.Fatalf("ESHU_DOCS_TRUTH_FILE verify failed: %v\n%s", err, envOut.String())
	}

	// Invalid schema fails cleanly
	badTruth := filepath.Join(dir, "bad-truth.json")
	if err := os.WriteFile(badTruth, []byte(`{"schema_version":"bad","core_commands":[],"http_endpoints":[]}`), 0o600); err != nil {
		t.Fatalf("write bad-truth.json: %v", err)
	}
	badCmd := newDocsVerifyCommand()
	badCmd.SetArgs([]string{docPath, "--truth-file", badTruth})
	if err := badCmd.Execute(); err == nil || !strings.Contains(err.Error(), "unsupported schema_version") {
		t.Fatalf("expected schema error, got %v", err)
	}
}

func TestDocsVerifyImageTruthAPIModeAndAutoSelection(t *testing.T) {
	lockCommandTree(t)
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_API_KEY", "")
	t.Setenv("ESHU_DOCS_TRUTH_FILE", "")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v0/supply-chain/container-images/identities" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("image_ref") == "ghcr.io/eshu-hq/live:v2.0.0" {
			_, _ = w.Write([]byte(`{"data":{"identities":[{"identity_id":"id-live","image_ref":"ghcr.io/eshu-hq/live:v2.0.0"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"identities":[]}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	docPath := filepath.Join(dir, "images.md")
	if err := os.WriteFile(docPath, []byte("Image: `ghcr.io/eshu-hq/live:v2.0.0`\n"), 0o600); err != nil {
		t.Fatalf("write images.md: %v", err)
	}

	// Auto mode with --service-url routes image verification to the API.
	cmd := newDocsVerifyCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{docPath, "--service-url", srv.URL, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("docs verify api image truth failed: %v\n%s", err, out.String())
	}
	var env docsverify.Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if env.Data.Summary.Valid != 1 || env.Data.Summary.Contradicted != 0 {
		t.Fatalf("unexpected api image summary: %+v", env.Data.Summary)
	}
}

func TestDocsVerifyInvalidFlagsReturnExitTwo(t *testing.T) {
	lockCommandTree(t)
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_API_KEY", "")

	for _, args := range [][]string{
		{"--limit", "0"},
		{"--max-document-bytes", "0"},
		{"--image-truth", "bogus"},
		{"--image-truth", "api"},
		{"--fail-on", "typo"},
		{"--fail-on", "contradicted,not_a_status"},
	} {
		cmd := newDocsVerifyCommand()
		cmd.SetArgs(args)
		err := cmd.Execute()
		assertExitCode(t, err, 2)
	}
}

func TestCommandTruthFromCobraExcludesHiddenHelpAndCompletion(t *testing.T) {
	root := &cobra.Command{Use: "eshu"}
	root.AddCommand(&cobra.Command{Use: "help", Short: "help"})
	root.AddCommand(&cobra.Command{Use: "completion", Short: "completion"})
	root.AddCommand(&cobra.Command{Use: "secret", Hidden: true})
	parent := &cobra.Command{Use: "demo"}
	parent.AddCommand(&cobra.Command{Use: "up [path]"})
	root.AddCommand(parent)

	got := map[string]bool{}
	for _, ct := range commandTruthFromCobra(root) {
		got[strings.Join(ct.Path, " ")] = ct.AllowsArgs
	}
	for _, excluded := range []string{"help", "completion", "secret"} {
		if _, ok := got[excluded]; ok {
			t.Fatalf("command %q should be excluded from commandTruthFromCobra", excluded)
		}
	}
	if allows, ok := got["demo up"]; !ok || !allows {
		t.Fatalf("expected 'demo up' with AllowsArgs=true, got %+v", got)
	}
}

func assertExitCode(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with exit code %d, got nil", want)
	}
	var coded interface{ ExitCode() int }
	if !errors.As(err, &coded) {
		t.Fatalf("expected coded exit error, got %T (%v)", err, err)
	}
	if coded.ExitCode() != want {
		t.Fatalf("exit code = %d, want %d (err=%v)", coded.ExitCode(), want, err)
	}
}
