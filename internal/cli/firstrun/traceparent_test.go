// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package firstrun

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

func TestAPIHealthyPropagatesTraceparent(t *testing.T) {
	const wantTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	t.Setenv(traceprop.EnvTraceparent, wantTP)

	var gotTP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if !APIHealthy(srv.URL) {
		t.Fatal("APIHealthy = false, want true")
	}
	if gotTP != wantTP {
		t.Fatalf("traceparent = %q, want %q", gotTP, wantTP)
	}
}
