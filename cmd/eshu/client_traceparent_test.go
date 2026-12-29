// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

var w3cTraceparentRE = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-01$`)

func TestAPIClientGeneratesValidTraceparent(t *testing.T) {
	t.Setenv(traceprop.EnvTraceparent, "")
	t.Setenv(traceprop.EnvTracestate, "stale=vendor")

	var gotTP, gotTS []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = append(gotTP, r.Header.Get(traceprop.HeaderTraceparent))
		gotTS = append(gotTS, r.Header.Get(traceprop.HeaderTracestate))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewAPIClient(srv.URL, "", "")
	var result map[string]any

	if err := client.Get("/api/v0/repositories", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if err := client.GetEnvelope("/api/v0/repositories", &result); err != nil {
		t.Fatalf("GetEnvelope() error = %v", err)
	}
	if err := client.Post("/api/v0/query", map[string]string{"q": "x"}, &result); err != nil {
		t.Fatalf("Post() error = %v", err)
	}
	if err := client.PostEnvelope("/api/v0/query", map[string]string{"q": "x"}, &result); err != nil {
		t.Fatalf("PostEnvelope() error = %v", err)
	}

	if len(gotTP) != 4 {
		t.Fatalf("server saw %d requests, want 4", len(gotTP))
	}
	for i, tp := range gotTP {
		if !w3cTraceparentRE.MatchString(tp) {
			t.Errorf("request %d traceparent = %q, want match %s", i, tp, w3cTraceparentRE)
		}
		if gotTS[i] != "" {
			t.Errorf("request %d tracestate = %q, want empty when TRACEPARENT unset", i, gotTS[i])
		}
	}
}

func TestAPIClientPropagatesEnvTraceparentAndTracestate(t *testing.T) {
	const (
		wantTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
		wantTS = "congo=t61rcWkgMzE,rojo=00f067aa0ba902b7"
	)
	t.Setenv(traceprop.EnvTraceparent, wantTP)
	t.Setenv(traceprop.EnvTracestate, wantTS)

	var gotTP, gotTS string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		gotTS = r.Header.Get(traceprop.HeaderTracestate)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewAPIClient(srv.URL, "", "")
	var result map[string]any
	if err := client.Get("/api/v0/repositories", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if gotTP != wantTP {
		t.Fatalf("traceparent = %q, want %q", gotTP, wantTP)
	}
	if gotTS != wantTS {
		t.Fatalf("tracestate = %q, want %q", gotTS, wantTS)
	}
}

func TestAPIClientFallsBackOnInvalidEnvTraceparent(t *testing.T) {
	t.Setenv(traceprop.EnvTraceparent, "not-a-valid-traceparent")
	t.Setenv(traceprop.EnvTracestate, "vendor=1")

	var gotTP, gotTS string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		gotTS = r.Header.Get(traceprop.HeaderTracestate)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewAPIClient(srv.URL, "", "")
	var result map[string]any
	if err := client.Get("/api/v0/repositories", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !w3cTraceparentRE.MatchString(gotTP) {
		t.Fatalf("traceparent = %q, want valid generated v00 header", gotTP)
	}
	if gotTS != "" {
		t.Fatalf("tracestate = %q, want empty when TRACEPARENT invalid", gotTS)
	}
}

func TestAPIClientCustomHTTPClientStillSendsTraceparent(t *testing.T) {
	const wantTP = "00-11111111111111111111111111111111-2222222222222222-01"
	t.Setenv(traceprop.EnvTraceparent, wantTP)

	var gotTP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := &APIClient{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	}
	var result map[string]any
	if err := client.Get("/api/v0/repositories", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if gotTP != wantTP {
		t.Fatalf("traceparent = %q, want %q", gotTP, wantTP)
	}
}

func TestDoctorSendsTraceparentHeader(t *testing.T) {
	const wantTP = "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-01"

	var gotTPs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTPs = append(gotTPs, r.Header.Get(traceprop.HeaderTraceparent))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("ESHU_HOME", t.TempDir())
	t.Setenv("ESHU_SERVICE_URL", srv.URL)
	t.Setenv("NEO4J_URI", "")
	t.Setenv("ESHU_POSTGRES_DSN", "")

	// Supplied TRACEPARENT is propagated.
	t.Setenv(traceprop.EnvTraceparent, wantTP)
	cmd, _, _ := newTestDoctorCommand()
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("doctor RunE (env): %v", err)
	}

	// Unset TRACEPARENT generates a fresh valid v00 header.
	t.Setenv(traceprop.EnvTraceparent, "")
	cmd2, _, _ := newTestDoctorCommand()
	if err := cmd2.RunE(cmd2, nil); err != nil {
		t.Fatalf("doctor RunE (fresh): %v", err)
	}

	if len(gotTPs) != 2 {
		t.Fatalf("health server saw %d requests, want 2", len(gotTPs))
	}
	if gotTPs[0] != wantTP {
		t.Errorf("env doctor traceparent = %q, want %q", gotTPs[0], wantTP)
	}
	if !w3cTraceparentRE.MatchString(gotTPs[1]) {
		t.Errorf("fresh doctor traceparent = %q, want valid generated v00", gotTPs[1])
	}
}
