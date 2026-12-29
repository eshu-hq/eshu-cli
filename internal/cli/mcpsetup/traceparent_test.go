// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpsetup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

func TestMCPSetupHTTPRequestsPropagateTraceparent(t *testing.T) {
	const (
		wantTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
		wantTS = "rojo=00f067aa0ba902b7"
	)
	t.Setenv(traceprop.EnvTraceparent, wantTP)
	t.Setenv(traceprop.EnvTracestate, wantTS)

	var seen []string
	var seenTS []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get(traceprop.HeaderTraceparent))
		seenTS = append(seenTS, r.Header.Get(traceprop.HeaderTracestate))
		switch {
		case r.URL.Path == "/.well-known/oauth-protected-resource":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Content-Type", "application/json")
			if r.Header.Get(mcpSessionHeader) == "" {
				w.Header().Set(mcpSessionHeader, "sess-1")
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[]}}`))
		}
	}))
	defer srv.Close()

	_ = HostedPostureProbe(srv.URL)
	if _, err := ListRemoteTools(context.Background(), nil, srv.URL+"/mcp", ""); err != nil {
		t.Fatalf("ListRemoteTools: %v", err)
	}
	if len(seen) < 4 {
		t.Fatalf("expected at least 4 requests (posture, init, notify, tools/list, delete), got %d", len(seen))
	}
	for i, tp := range seen {
		if tp != wantTP || seenTS[i] != wantTS {
			t.Errorf("request %d headers = (%q, %q), want (%q, %q)", i, tp, seenTS[i], wantTP, wantTS)
		}
	}
}
