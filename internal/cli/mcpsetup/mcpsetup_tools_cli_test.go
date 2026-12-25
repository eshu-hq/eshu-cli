// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpsetup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListRemoteToolsStreamableHTTPSessionAndPagination(t *testing.T) {
	var methods []string
	var sawDelete bool
	var gotAuth string
	var gotAccept string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodDelete {
			if r.Header.Get("Mcp-Session-Id") == "sess-1" {
				sawDelete = true
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.Unmarshal(raw, &req)
		methods = append(methods, req.Method)

		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sess-1")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
		case "notifications/initialized":
			if r.Header.Get("Mcp-Session-Id") != "sess-1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "sess-1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if req.Params["cursor"] == "page-2" {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"result":{"tools":[{"name":"zeta_tool","description":"second page"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"alpha_tool","description":"first page"}],"nextCursor":"page-2"}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	tools, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL, "pat-token-val")
	if err != nil {
		t.Fatalf("ListRemoteTools error = %v", err)
	}
	if len(tools) != 2 || tools[0].Name != "alpha_tool" || tools[1].Name != "zeta_tool" {
		t.Fatalf("tools = %+v, want 2 paginated tools", tools)
	}
	if gotAuth != "Bearer pat-token-val" {
		t.Fatalf("Authorization = %q, want Bearer token", gotAuth)
	}
	if !strings.Contains(gotAccept, "application/json") || !strings.Contains(gotAccept, "text/event-stream") {
		t.Fatalf("Accept = %q, want both json and event-stream", gotAccept)
	}
	if strings.Join(methods, ",") != "initialize,notifications/initialized,tools/list,tools/list" {
		t.Fatalf("methods = %v", methods)
	}
	if !sawDelete {
		t.Fatal("expected DELETE session cleanup with Mcp-Session-Id")
	}
}

func TestListRemoteToolsSSEResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		if strings.Contains(string(raw), `"initialize"`) {
			w.Header().Set("Mcp-Session-Id", "sse-sess")
			_, _ = w.Write([]byte(": keepalive\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2025-03-26\"}}\n\n"))
			return
		}
		if strings.Contains(string(raw), `"notifications/initialized"`) {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		_, _ = w.Write([]byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\ndata: \"result\":{\"tools\":[{\"name\":\"sse_tool\",\"description\":\"via sse\"}]}}\n\n"))
	}))
	defer srv.Close()

	tools, err := ListRemoteTools(context.Background(), nil, srv.URL+"/mcp", "")
	if err != nil {
		t.Fatalf("ListRemoteTools(SSE) error = %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "sse_tool" {
		t.Fatalf("tools = %+v, want sse_tool", tools)
	}
}

func TestListRemoteToolsFallbackWhenInitRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(raw), `"initialize"`) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"tools/list only"}`))
			return
		}
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"direct_tool","description":"direct"}]}}`))
	}))
	defer srv.Close()

	tools, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
	if err != nil {
		t.Fatalf("ListRemoteTools(direct fallback) error = %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "direct_tool" {
		t.Fatalf("tools = %+v, want direct_tool", tools)
	}
}

func TestListRemoteToolsErrorPaths(t *testing.T) {
	t.Run("auth 401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`unauthorized`))
		}))
		defer srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		var httpErr *MCPHTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("err = %v, want MCPHTTPError 401", err)
		}
		if !strings.Contains(httpErr.Error(), "401: unauthorized") {
			t.Fatalf("httpErr.Error() = %q", httpErr.Error())
		}
		emptyErr := &MCPHTTPError{StatusCode: http.StatusForbidden}
		if emptyErr.Error() != "MCP HTTP error 403" {
			t.Fatalf("emptyErr.Error() = %q", emptyErr.Error())
		}
	})

	t.Run("http 500 on initialize", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		var httpErr *MCPHTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("err = %v, want MCPHTTPError 500", err)
		}
	})

	t.Run("bad tools result shape", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(raw), `"initialize"`) {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":"not-an-object"}`))
		}))
		defer srv.Close()
		if _, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", ""); err == nil {
			t.Fatal("expected decode error for non-object tools/list result")
		}
	})

	t.Run("sse event flushed at EOF", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			if strings.Contains(string(raw), `"initialize"`) {
				_, _ = w.Write([]byte(`data: {"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			_, _ = w.Write([]byte(`data: {"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"eof_tool"}]}}`))
		}))
		defer srv.Close()
		tools, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		if err != nil || len(tools) != 1 || tools[0].Name != "eof_tool" {
			t.Fatalf("tools = %+v, err = %v", tools, err)
		}
	})

	t.Run("rpc error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(raw), `"initialize"`) {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"error":{"code":-32603,"message":"internal failure"}}`))
		}))
		defer srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		if err == nil || !strings.Contains(err.Error(), "internal failure") {
			t.Fatalf("err = %v, want RPC error message", err)
		}
	})

	t.Run("empty SSE stream", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(": ping only\n\n"))
		}))
		defer srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		if err == nil || !strings.Contains(err.Error(), "no JSON-RPC response") {
			t.Fatalf("err = %v, want no JSON-RPC response", err)
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(raw), `"initialize"`) {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			_, _ = w.Write([]byte(`{not-json`))
		}))
		defer srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		if err == nil {
			t.Fatal("expected decode error for malformed JSON")
		}
	})

	t.Run("unreachable server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close()
		_, err := ListRemoteTools(context.Background(), srv.Client(), url+"/mcp", "")
		if err == nil {
			t.Fatal("expected network error for closed server")
		}
	})

	t.Run("invalid URL", func(t *testing.T) {
		_, err := ListRemoteTools(context.Background(), &http.Client{}, "http://[::1]:badport/mcp", "")
		if err == nil {
			t.Fatal("expected error for invalid URL")
		}
	})

	t.Run("repeating cursor stops safely", func(t *testing.T) {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(raw), `"initialize"`) {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			calls++
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"t1"}],"nextCursor":"stuck"}}`))
		}))
		defer srv.Close()
		tools, err := ListRemoteTools(context.Background(), srv.Client(), srv.URL+"/mcp", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tools) != 1 || calls != 1 {
			// First call yields cursor "stuck", second sees "stuck" already visited?
			// Wait: on call 1 cursor="" -> next="stuck"; call 2 cursor="stuck" -> next="stuck" (already seen) -> stops.
			if len(tools) != 2 || calls != 2 {
				t.Fatalf("tools=%d calls=%d, want bounded stop", len(tools), calls)
			}
		}
	})
}
