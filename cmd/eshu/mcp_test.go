// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func newTestMCPSetupCommand(t *testing.T) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd := newMCPSetupCmd()
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetIn(strings.NewReader(""))
	return cmd, &stdout
}

// hostedStubServer serves the hosted --verify and mcp tools probes: the RFC
// 9728 discovery route 404s (token posture), /health is public, the query
// route requires a bearer, and Streamable HTTP /mcp answers initialize and
// tools/list.
func hostedStubServer(t *testing.T, queryAuth *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/health":
			_, _ = w.Write([]byte(`ok`))
		case strings.HasPrefix(r.URL.Path, "/api/v0/index-status"):
			if r.Header.Get("Authorization") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			*queryAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"status":"ready"}`))
		case r.URL.Path == "/mcp":
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			if r.Header.Get("Authorization") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			*queryAuth = r.Header.Get("Authorization")
			switch {
			case strings.Contains(string(raw), `"method":"initialize"`):
				w.Header().Set("Mcp-Session-Id", "test-session")
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
			case strings.Contains(string(raw), `"method":"notifications/initialized"`):
				w.WriteHeader(http.StatusAccepted)
			case strings.Contains(string(raw), `"method":"tools/list"`):
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"find_tool","description":"find a tool\nsecond line","inputSchema":{"type":"object"}},{"name":"call_tool","description":"call a tool","inputSchema":{"type":"object"}}]}}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

// TestMCPSetupPrintsLocalSnippet pins the offline print path: the generic
// local snippet is fully deterministic and carries no secret.
func TestMCPSetupPrintsLocalSnippet(t *testing.T) {
	cmd, stdout := newTestMCPSetupCommand(t)
	setCmdFlags(t, cmd, map[string]string{"platform": "generic"})
	if err := cmd.RunE(cmd, []string{}); err != nil {
		t.Fatalf("setup RunE error = %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, `"command": "eshu-local"`) || !strings.Contains(out, `"mcpServers"`) || strings.Contains(out, `"command": "eshu"`) {
		t.Fatalf("setup snippet = %q, want local stdio entry spawning eshu-local", out)
	}
	if strings.Contains(strings.ToLower(out), "bearer") && strings.Contains(out, "eshu_") {
		t.Fatalf("setup snippet leaks a secret: %q", out)
	}
}

// TestMCPSetupVerifyHosted pins the hosted --verify flow against the stub
// deployment: health, remote tools/list (decoded via wirecontract), and the
// token-posture first query all run, and the report is all-OK.
func TestMCPSetupVerifyHosted(t *testing.T) {
	var queryAuth string
	srv := hostedStubServer(t, &queryAuth)
	defer srv.Close()
	t.Setenv("ESHU_MCP_TOKEN", "personal-pat-token")

	cmd, stdout := newTestMCPSetupCommand(t)
	setCmdFlags(t, cmd, map[string]string{
		"platform":    "generic",
		"hosted":      "true",
		"verify":      "true",
		"service-url": srv.URL,
		"auth":        "token",
	})
	// Resolve the client against the stub: --service-url feeds BaseURL.
	if err := cmd.RunE(cmd, []string{}); err != nil {
		t.Fatalf("setup --verify RunE error = %v, report:\n%s", err, stdout.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "Auth posture: token (per-user ESHU_MCP_TOKEN)") {
		t.Fatalf("verify report missing posture line:\n%s", out)
	}
	if !strings.Contains(out, "2 tools advertised by the deployment") {
		t.Fatalf("verify report missing remote tools stage:\n%s", out)
	}
	if queryAuth != "Bearer "+"personal-pat-token" {
		t.Fatalf("query auth = %q, want the personal token", queryAuth)
	}
}

// TestMCPSetupHostedDefaultsToPort8081AndStreamableHTTP pins #13284: when no
// service URL is configured, hosted setup targets http://localhost:8081/mcp
// (never port 8080 or /mcp/message), and passing /mcp does not double-append.
func TestMCPSetupHostedDefaultsToPort8081AndStreamableHTTP(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", "")
	t.Setenv("ESHU_MCP_URL", "")

	cmd, stdout := newTestMCPSetupCommand(t)
	setCmdFlags(t, cmd, map[string]string{
		"platform": "cursor",
		"hosted":   "true",
		"auth":     "token",
	})
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("setup RunE error = %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, `"url": "http://localhost:8081/mcp"`) {
		t.Fatalf("cursor hosted snippet = \n%s\nwant http://localhost:8081/mcp", out)
	}
	if strings.Contains(out, ":8080") || strings.Contains(out, "/mcp/message") {
		t.Fatalf("cursor hosted snippet leaked legacy port or path:\n%s", out)
	}

	agyCmd, agyOut := newTestMCPSetupCommand(t)
	setCmdFlags(t, agyCmd, map[string]string{
		"platform":    "antigravity",
		"hosted":      "true",
		"auth":        "token",
		"service-url": "http://my-host:8081/mcp",
	})
	if err := agyCmd.RunE(agyCmd, nil); err != nil {
		t.Fatalf("antigravity setup RunE error = %v", err)
	}
	if !strings.Contains(agyOut.String(), `"serverUrl": "http://my-host:8081/mcp"`) {
		t.Fatalf("antigravity hosted snippet = \n%s\nwant serverUrl without double /mcp", agyOut.String())
	}
}

// TestMCPSetupVerifyHostedWithMCPSuffix verifies that passing --service-url
// ending with /mcp still probes /health, /api/v0/index-status, and /mcp.
func TestMCPSetupVerifyHostedWithMCPSuffix(t *testing.T) {
	var queryAuth string
	srv := hostedStubServer(t, &queryAuth)
	defer srv.Close()
	t.Setenv("ESHU_MCP_TOKEN", "personal-pat-token")

	cmd, stdout := newTestMCPSetupCommand(t)
	setCmdFlags(t, cmd, map[string]string{
		"platform":    "antigravity",
		"hosted":      "true",
		"verify":      "true",
		"service-url": srv.URL + "/mcp",
		"auth":        "token",
	})
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("setup --verify RunE error = %v, report:\n%s", err, stdout.String())
	}
	if !strings.Contains(stdout.String(), "2 tools advertised by the deployment") {
		t.Fatalf("verify report = \n%s", stdout.String())
	}
}

func newTestMCPToolsCommand(t *testing.T) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd := newMCPToolsCmd()
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetIn(strings.NewReader(""))
	return cmd, &stdout
}

func TestMCPToolsListsSortedToolsAndJSON(t *testing.T) {
	var gotAuth string
	srv := hostedStubServer(t, &gotAuth)
	defer srv.Close()
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_MCP_TOKEN", "pat-tools-token")
	t.Setenv("ESHU_MCP_URL", srv.URL)

	cmd, stdout := newTestMCPToolsCommand(t)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("mcp tools RunE error = %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "MCP tools (2)") {
		t.Fatalf("mcp tools output missing count:\n%s", out)
	}
	callIdx := strings.Index(out, "call_tool")
	findIdx := strings.Index(out, "find_tool")
	if callIdx < 0 || findIdx < 0 || callIdx > findIdx {
		t.Fatalf("mcp tools output not sorted:\n%s", out)
	}
	if strings.Contains(out, "second line") {
		t.Fatalf("mcp tools output should keep one-line descriptions:\n%s", out)
	}
	const wantToolsToken = "pat-tools-token"
	if strings.Contains(out, wantToolsToken) {
		t.Fatalf("mcp tools leaked token in output:\n%s", out)
	}
	if gotAuth != "Bearer "+wantToolsToken {
		t.Fatalf("auth = %q, want Bearer header for tools token", gotAuth)
	}

	jsonCmd, jsonOut := newTestMCPToolsCommand(t)
	setCmdFlags(t, jsonCmd, map[string]string{"json": "true", "service-url": srv.URL + "/mcp"})
	if err := jsonCmd.RunE(jsonCmd, nil); err != nil {
		t.Fatalf("mcp tools --json RunE error = %v", err)
	}
	if !strings.Contains(jsonOut.String(), `"count": 2`) || !strings.Contains(jsonOut.String(), `"call_tool"`) {
		t.Fatalf("mcp tools --json output = \n%s", jsonOut.String())
	}
}

func TestMCPToolsEmptyAndErrorGuidance(t *testing.T) {
	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_MCP_TOKEN", "")
	t.Setenv("ESHU_API_KEY", "")

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}`))
	}))
	defer emptySrv.Close()

	cmd, stdout := newTestMCPToolsCommand(t)
	setCmdFlags(t, cmd, map[string]string{"service-url": emptySrv.URL})
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("empty tools RunE error = %v", err)
	}
	if !strings.Contains(stdout.String(), "No MCP tools advertised") {
		t.Fatalf("empty tools output = %q", stdout.String())
	}

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`unauthorized`))
	}))
	defer authSrv.Close()
	authCmd, _ := newTestMCPToolsCommand(t)
	setCmdFlags(t, authCmd, map[string]string{"service-url": authSrv.URL})
	if err := authCmd.RunE(authCmd, nil); err == nil || !strings.Contains(err.Error(), "ESHU_MCP_TOKEN") {
		t.Fatalf("401 tools err = %v, want ESHU_MCP_TOKEN guidance", err)
	}

	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()
	offCmd, _ := newTestMCPToolsCommand(t)
	setCmdFlags(t, offCmd, map[string]string{"service-url": closedURL})
	err := offCmd.RunE(offCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "--service-url") || !strings.Contains(err.Error(), "eshu mcp setup") {
		t.Fatalf("unreachable tools err = %v, want actionable guidance", err)
	}
}

// TestMCPSetupVerifyLocalFailsToolsStage pins the thin-CLI boundary: with no
// embedded tool surface and no endpoint, the tools stage fails closed instead
// of passing on a list the binary does not carry.
func TestMCPSetupVerifyLocalFailsToolsStage(t *testing.T) {
	cmd, stdout := newTestMCPSetupCommand(t)
	setCmdFlags(t, cmd, map[string]string{"verify": "true"})
	err := cmd.RunE(cmd, []string{})
	if err == nil {
		t.Fatal("local --verify returned nil, want tools-stage failure")
	}
	if !strings.Contains(stdout.String(), "tools visible: no tool surface available") {
		t.Fatalf("verify report = %q, want tools fail-closed", stdout.String())
	}
}

// TestMCPCommandsRegistered pins the Tier-2 wiring: the mcp parent, the thin
// setup verb and its m alias, the static tools verb, and the RUNTIME start
// stub.
func TestMCPCommandsRegistered(t *testing.T) {
	for _, args := range [][]string{
		{"mcp"}, {"m"}, {"mcp", "setup"}, {"mcp", "tools"}, {"mcp", "start"},
	} {
		t.Run(strings.Join(args, "-"), func(t *testing.T) {
			cmd, _, err := rootCmd.Find(args)
			if err != nil {
				t.Fatalf("find %v: %v", args, err)
			}
			if cmd == nil || cmd.Name() != args[len(args)-1] {
				t.Fatalf("command %v not registered", args)
			}
		})
	}
}

// TestMCPStartProfileHelpHasNoStaleNornicDBText verifies that the --profile
// flag help on `eshu mcp start` does not advertise NornicDB.
func TestMCPStartProfileHelpHasNoStaleNornicDBText(t *testing.T) {
	cmd := newMCPParentCommand()
	startCmd, _, err := cmd.Find([]string{"start"})
	if err != nil {
		t.Fatalf("find mcp start: %v", err)
	}
	f := startCmd.Flags().Lookup("profile")
	if f == nil {
		t.Fatal("mcp start missing --profile flag")
	}
	if strings.Contains(strings.ToLower(f.Usage), "nornicdb") {
		t.Fatalf("mcp start --profile usage still mentions NornicDB: %q", f.Usage)
	}
}
