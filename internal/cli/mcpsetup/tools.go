// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpsetup

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

const (
	mcpProtocolVersion   = "2025-03-26"
	mcpClientVersion     = "1.0.0"
	mcpSessionHeader     = "Mcp-Session-Id"
	mcpAcceptHeader      = "application/json, text/event-stream"
	maxToolListPages     = 50
	maxSSEScanBytes      = 4 * 1024 * 1024
	maxMCPResponseBytes  = 4 * 1024 * 1024
	maxMCPDrainBytes     = 64 * 1024
	maxMCPErrorBodyBytes = 512
	mcpCleanupTimeout    = 3 * time.Second
)

// MCPHTTPError records a non-2xx HTTP status returned by an MCP endpoint.
type MCPHTTPError struct {
	StatusCode int
	Body       string
}

func (e *MCPHTTPError) Error() string {
	body := strings.TrimSpace(e.Body)
	if body == "" {
		return fmt.Sprintf("MCP HTTP error %d", e.StatusCode)
	}
	return fmt.Sprintf("MCP HTTP error %d: %s", e.StatusCode, body)
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpRPCResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *mcpRPCError    `json:"error,omitempty"`
}

// ListRemoteTools queries a Streamable HTTP MCP endpoint (/mcp) for its
// advertised tools using JSON-RPC over HTTP. It performs an initialize
// handshake when supported to obtain a session ID (Mcp-Session-Id), supports
// both direct application/json and text/event-stream SSE response frames,
// follows cursor pagination, and closes any created session on exit.
func ListRemoteTools(ctx context.Context, client *http.Client, endpointURL, token string) ([]wirecontract.ToolDefinition, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second, Transport: traceprop.NewTransport(nil)}
	}
	endpoint := HostedEndpointURL(endpointURL, false)

	sessionID, err := initMCPSession(ctx, client, endpoint, token)
	if err != nil {
		return nil, err
	}
	if sessionID != "" {
		notifyMCPInitialized(ctx, client, endpoint, token, sessionID)
		defer func() {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mcpCleanupTimeout)
			defer cancel()
			deleteMCPSession(cleanupCtx, client, endpoint, token, sessionID)
		}()
	}

	var (
		allTools    []wirecontract.ToolDefinition
		cursor      string
		seenCursors = make(map[string]bool)
	)
	for pageNum := range maxToolListPages {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      pageNum + 2,
			"method":  "tools/list",
			"params":  params,
		}
		rpcResp, _, err := postMCPJSONRPC(ctx, client, endpoint, token, sessionID, payload)
		if err != nil {
			return nil, err
		}
		if rpcResp.Error != nil {
			return nil, fmt.Errorf("MCP tools/list error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
		}
		var page struct {
			Tools      []wirecontract.ToolDefinition `json:"tools"`
			NextCursor string                        `json:"nextCursor"`
		}
		if len(rpcResp.Result) > 0 {
			if err := json.Unmarshal(rpcResp.Result, &page); err != nil {
				return nil, fmt.Errorf("decode MCP tools/list result: %w", err)
			}
		}
		allTools = append(allTools, page.Tools...)
		if page.NextCursor == "" || seenCursors[page.NextCursor] {
			break
		}
		seenCursors[page.NextCursor] = true
		cursor = page.NextCursor
	}
	return allTools, nil
}

func initMCPSession(ctx context.Context, client *http.Client, endpoint, token string) (string, error) {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo": map[string]any{
				"name":    "eshu-cli",
				"version": mcpClientVersion,
			},
		},
	}
	rpcResp, sessionID, err := postMCPJSONRPC(ctx, client, endpoint, token, "", payload)
	if err == nil {
		if rpcResp != nil && rpcResp.Error != nil {
			if rpcResp.Error.Code == -32601 {
				// Stateless endpoints that report method-not-found on initialize still
				// allow tools/list without a session ID.
				return "", nil
			}
			return "", fmt.Errorf("MCP initialize error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
		}
		return sessionID, nil
	}
	var httpErr *MCPHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed:
			// Minimal stateless endpoints that only accept tools/list reject initialize;
			// proceed without a session ID so tools/list can still succeed.
			return "", nil
		}
	}
	return "", err
}

func notifyMCPInitialized(ctx context.Context, client *http.Client, endpoint, token, sessionID string) {
	body := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	setMCPHeaders(req, token, sessionID)
	resp, err := client.Do(req) // #nosec G107 -- endpoint is operator-configured MCP service URL
	if err != nil {
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, maxMCPDrainBytes)
	_ = resp.Body.Close()
}

func deleteMCPSession(ctx context.Context, client *http.Client, endpoint, token, sessionID string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set(mcpSessionHeader, sessionID)
	traceprop.InjectRequest(req)
	resp, err := client.Do(req) // #nosec G107 -- endpoint is operator-configured MCP service URL
	if err != nil {
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, maxMCPDrainBytes)
	_ = resp.Body.Close()
}

func setMCPHeaders(req *http.Request, token, sessionID string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", mcpAcceptHeader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sessionID != "" {
		req.Header.Set(mcpSessionHeader, sessionID)
	}
	traceprop.InjectRequest(req)
}

func postMCPJSONRPC(ctx context.Context, client *http.Client, endpoint, token, sessionID string, payload any) (*mcpRPCResponse, string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("marshal MCP request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("create MCP request: %w", err)
	}
	setMCPHeaders(req, token, sessionID)

	resp, err := client.Do(req) // #nosec G107 -- endpoint is operator-configured MCP service URL
	if err != nil {
		return nil, "", fmt.Errorf("MCP request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxMCPResponseBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read MCP response: %w", err)
	}
	if len(respBody) > maxMCPResponseBytes {
		return nil, "", fmt.Errorf("MCP response exceeded %d bytes", maxMCPResponseBytes)
	}
	if resp.StatusCode >= 400 {
		errBody := strings.TrimSpace(string(respBody))
		if len(errBody) > maxMCPErrorBodyBytes {
			errBody = errBody[:maxMCPErrorBodyBytes] + "..."
		}
		return nil, "", &MCPHTTPError{StatusCode: resp.StatusCode, Body: errBody}
	}
	decoded, err := decodeMCPRPCResponse(resp.Header.Get("Content-Type"), respBody)
	if err != nil {
		return nil, "", err
	}
	return decoded, strings.TrimSpace(resp.Header.Get(mcpSessionHeader)), nil
}

func decodeMCPRPCResponse(contentType string, body []byte) (*mcpRPCResponse, error) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/event-stream") {
		return decodeSSERPCResponse(body)
	}
	var rpcResp mcpRPCResponse
	if err := json.Unmarshal(body, &rpcResp); err != nil {
		return nil, fmt.Errorf("decode MCP JSON response: %w", err)
	}
	return &rpcResp, nil
}

func decodeSSERPCResponse(body []byte) (*mcpRPCResponse, error) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 64*1024), maxSSEScanBytes)
	var dataLines []string
	flush := func() *mcpRPCResponse {
		if len(dataLines) == 0 {
			return nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = dataLines[:0]
		var rpcResp mcpRPCResponse
		if err := json.Unmarshal([]byte(payload), &rpcResp); err == nil && (len(rpcResp.Result) > 0 || rpcResp.Error != nil) {
			return &rpcResp
		}
		return nil
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			if resp := flush(); resp != nil {
				return resp, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			value = strings.TrimPrefix(value, " ")
			dataLines = append(dataLines, value)
		}
	}
	if resp := flush(); resp != nil {
		return resp, nil
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan MCP SSE response: %w", err)
	}
	return nil, errors.New("MCP SSE stream contained no JSON-RPC response")
}
