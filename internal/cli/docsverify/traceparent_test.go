// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

func TestAPIContainerImageResolverPropagatesTraceparent(t *testing.T) {
	const wantTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	t.Setenv(traceprop.EnvTraceparent, wantTP)

	var gotTP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(traceprop.HeaderTraceparent)
		_, _ = w.Write([]byte(`{"data":{"identities":[]}}`))
	}))
	defer srv.Close()

	resolver := APIContainerImageResolver(APIImageClientConfig{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	res := resolver(DocumentInput{Path: "README.md"}, "ghcr.io/eshu-hq/api:v1.0.0")
	if !res.Supported {
		t.Fatalf("res = %+v, want supported", res)
	}
	if gotTP != wantTP {
		t.Fatalf("traceparent = %q, want %q", gotTP, wantTP)
	}
}
