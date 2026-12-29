// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package demo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

func TestDemoHTTPClientsPropagateTraceparent(t *testing.T) {
	const wantTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	t.Setenv(traceprop.EnvTraceparent, wantTP)

	var gotTP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		_, _ = w.Write([]byte(`{"status":"healthy","repository_count":1,"queue":{"outstanding":0}}`))
	}))
	defer srv.Close()

	status, err := probeIndexStatus(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatalf("probeIndexStatus: %v", err)
	}
	if !status.Complete() {
		t.Fatalf("status = %+v, want complete", status)
	}
	if gotTP != wantTP {
		t.Fatalf("traceparent = %q, want %q", gotTP, wantTP)
	}
}
