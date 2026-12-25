// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/localhost"
	"github.com/eshu-hq/eshu-cli/internal/cli/scan"
)

func newVulnScanCleanServer(t *testing.T, absRepo string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v0/status/pipeline":
			_, _ = w.Write([]byte(`{"health":{"state":"healthy"},"queue":{"outstanding":0},"generation_history":{"completed":1}}`))
		case "/api/v0/repositories":
			_, _ = w.Write([]byte(`{"count":1,"repositories":[{"id":"repo-local","name":"local","path":"` + absRepo + `","local_path":"` + absRepo + `"}]}`))
		case "/api/v0/supply-chain/impact/findings":
			_, _ = w.Write([]byte(`{"data":{"findings":[],"count":0,"limit":50,"truncated":false,"readiness":{"readiness_state":"ready_zero_findings","target_scope":{"repository_id":"repo-local"},"evidence_sources":[{"family":"package.consumption","fact_count":2,"freshness":"fresh"},{"family":"package.registry","fact_count":1,"freshness":"fresh"},{"family":"vulnerability.advisory","fact_count":80,"freshness":"fresh"}],"source_snapshots":[{"source":"osv","ecosystem":"npm","freshness":"fresh","complete":true}],"freshness":"fresh","counts":{"findings_returned":0,"evidence_facts_total":83}}},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestVulnScanRepo_ConfiguredServiceSkipsLocalHostAutostart(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", "")

	repoDir := t.TempDir()
	absRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		absRepo = repoDir
	}
	srv := newVulnScanCleanServer(t, absRepo)
	defer srv.Close()

	origPrepare := prepareLocalHostSessionFn
	t.Cleanup(func() { prepareLocalHostSessionFn = origPrepare })
	prepareLocalHostSessionFn = func(context.Context, string, io.Writer) (*vulnScanLocalRuntime, error) {
		t.Fatal("prepareLocalHostSessionFn must not be called when --service-url is configured")
		return nil, nil
	}

	origRuntime := scanRuntimeFor
	t.Cleanup(func() { scanRuntimeFor = origRuntime })
	scanRuntimeFor = func(client *APIClient) scan.Runtime {
		rt := defaultScanRuntime(client)
		rt.LookPath = func(string) (string, error) { return "/bin/eshu-bootstrap-index", nil }
		rt.RunBootstrap = func(context.Context, string, []string, []string, io.Writer, io.Writer) error { return nil }
		return rt
	}

	cmd := newTestVulnScanRepoCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(io.Discard)
	_ = cmd.Flags().Set("service-url", srv.URL)
	if err := runVulnScanRepo(cmd, []string{repoDir}); err != nil {
		t.Fatalf("configured-service runVulnScanRepo: %v", err)
	}
}

func TestVulnScanRepo_LocalHostAutostartWiresBootstrapAndClosesSession(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("PATH", t.TempDir()) // no eshu-bootstrap-index on PATH; local-host owns lookup

	repoDir := t.TempDir()
	absRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		absRepo = repoDir
	}
	srv := newVulnScanCleanServer(t, absRepo)
	defer srv.Close()

	var (
		gotWorkspace   string
		bootstrapCalls int
		closeCalls     int
	)
	origPrepare := prepareLocalHostSessionFn
	t.Cleanup(func() { prepareLocalHostSessionFn = origPrepare })
	prepareLocalHostSessionFn = func(_ context.Context, workspaceRoot string, _ io.Writer) (*vulnScanLocalRuntime, error) {
		gotWorkspace = workspaceRoot
		return &vulnScanLocalRuntime{
			APIURL:     srv.URL,
			CoreBinary: "/fake/eshu-core",
			RunBootstrap: func(_ context.Context, _ string, args []string, _ []string, _ io.Writer, _ io.Writer) error {
				bootstrapCalls++
				if len(args) == 0 || args[0] != "eshu-bootstrap-index" {
					t.Errorf("unexpected bootstrap args: %v", args)
				}
				return nil
			},
			Close: func() error {
				closeCalls++
				return nil
			},
		}, nil
	}

	cmd := newTestVulnScanRepoCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	_ = cmd.Flags().Set("json", "true")
	if err := runVulnScanRepo(cmd, []string{repoDir}); err != nil {
		t.Fatalf("autostart runVulnScanRepo: %v", err)
	}
	if gotWorkspace == "" {
		t.Fatal("expected non-empty workspace root passed to prepareLocalHostSessionFn")
	}
	if bootstrapCalls != 1 {
		t.Fatalf("bootstrapCalls = %d, want 1", bootstrapCalls)
	}
	if closeCalls != 1 {
		t.Fatalf("closeCalls = %d, want 1", closeCalls)
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("decode JSON envelope: %v", err)
	}
}

func TestVulnScanRepo_LocalHostStartupAndSetupFailureCleanup(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", "")
	repoDir := t.TempDir()

	t.Run("session start error propagates", func(t *testing.T) {
		origPrepare := prepareLocalHostSessionFn
		t.Cleanup(func() { prepareLocalHostSessionFn = origPrepare })
		prepareLocalHostSessionFn = func(context.Context, string, io.Writer) (*vulnScanLocalRuntime, error) {
			return nil, errors.New("boom start failed")
		}
		cmd := newTestVulnScanRepoCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := runVulnScanRepo(cmd, []string{repoDir})
		if err == nil || !strings.Contains(err.Error(), "boom start failed") {
			t.Fatalf("got err %v, want boom start failed", err)
		}
	})

	t.Run("empty API URL closes session before returning", func(t *testing.T) {
		closed := false
		origPrepare := prepareLocalHostSessionFn
		t.Cleanup(func() { prepareLocalHostSessionFn = origPrepare })
		prepareLocalHostSessionFn = func(context.Context, string, io.Writer) (*vulnScanLocalRuntime, error) {
			return &vulnScanLocalRuntime{
				APIURL: "",
				Close: func() error {
					closed = true
					return nil
				},
			}, nil
		}
		cmd := newTestVulnScanRepoCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := runVulnScanRepo(cmd, []string{repoDir})
		if err == nil || !strings.Contains(err.Error(), "empty API URL") {
			t.Fatalf("got err %v, want empty API URL error", err)
		}
		if !closed {
			t.Fatal("expected session Close to be called on setup failure")
		}
	})

	t.Run("bootstrap failure still closes session", func(t *testing.T) {
		absRepo, err := filepath.EvalSymlinks(repoDir)
		if err != nil {
			absRepo = repoDir
		}
		srv := newVulnScanCleanServer(t, absRepo)
		defer srv.Close()

		closed := false
		origPrepare := prepareLocalHostSessionFn
		t.Cleanup(func() { prepareLocalHostSessionFn = origPrepare })
		prepareLocalHostSessionFn = func(context.Context, string, io.Writer) (*vulnScanLocalRuntime, error) {
			return &vulnScanLocalRuntime{
				APIURL: srv.URL,
				RunBootstrap: func(context.Context, string, []string, []string, io.Writer, io.Writer) error {
					return errors.New("bootstrap failed")
				},
				Close: func() error {
					closed = true
					return nil
				},
			}, nil
		}
		cmd := newTestVulnScanRepoCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err = runVulnScanRepo(cmd, []string{repoDir})
		if err == nil || !strings.Contains(err.Error(), "bootstrap failed") {
			t.Fatalf("got err %v, want bootstrap failed", err)
		}
		if !closed {
			t.Fatal("expected session Close to be called after bootstrap failure")
		}
	})
}

func TestVulnScanRepo_LocalHostEndToEndFakeCoreBinary(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("PATH", t.TempDir())

	repoDir := t.TempDir()
	absRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		absRepo = repoDir
	}
	srv := newVulnScanCleanServer(t, absRepo)
	defer srv.Close()

	closedMarker := filepath.Join(t.TempDir(), "closed")
	bootMarker := filepath.Join(t.TempDir(), "boot")
	fakeCore := filepath.Join(t.TempDir(), "fake-eshu-core")
	script := fmt.Sprintf(`#!/bin/sh
set -eu
case "$1:$2" in
  local-host:handshake)
    printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
    exit 0
    ;;
  local-host:session)
    printf '{"protocol":"local-host/v1","version":1,"workspace_root":"%s","workspace_id":"ws-e2e","api_url":"%s","attached":false,"profile":"local_authoritative","graph_backend":"neo4j"}\n'
    read _ || true
    : > "%s"
    exit 0
    ;;
  local-host:bootstrap-index)
    printf '%%s\n' "$@" > "%s"
    exit 0
    ;;
  *)
    exit 2
    ;;
esac
`, absRepo, srv.URL, closedMarker, bootMarker)
	if err := os.WriteFile(fakeCore, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(localhost.EnvLocalHostBin, fakeCore)

	cmd := newTestVulnScanRepoCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	_ = cmd.Flags().Set("json", "true")
	if err := runVulnScanRepo(cmd, []string{repoDir}); err != nil {
		t.Fatalf("end-to-end local-host runVulnScanRepo: %v", err)
	}
	if _, err := os.Stat(bootMarker); err != nil {
		t.Fatalf("expected bootstrap-index invocation: %v", err)
	}
	if _, err := os.Stat(closedMarker); err != nil {
		t.Fatalf("expected local-host session cleanup on exit: %v", err)
	}
}
