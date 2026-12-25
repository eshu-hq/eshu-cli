// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAPIContainerImageResolverSuccessAbsenceMemoizationAndFailures(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("Accept"); got != eshuEnvelopeMIMEType {
			t.Errorf("Accept = %q, want %q", got, eshuEnvelopeMIMEType)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer C4N4RY-token" {
			t.Errorf("Authorization = %q, want Bearer C4N4RY-token", got)
		}
		ref := r.URL.Query().Get("image_ref")
		switch ref {
		case "ghcr.io/eshu-hq/api:v1.0.0":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":{"identities":[{"identity_id":"id-1","image_ref":"ghcr.io/eshu-hq/api:v1.0.0","outcome":"verified"}]}}`))
		case "ghcr.io/eshu-hq/absent:v1.0.0":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":{"identities":[]}}`))
		case "ghcr.io/eshu-hq/err500:v1.0.0":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`internal error`))
		case "ghcr.io/eshu-hq/errenv:v1.0.0":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":{"identities":[]},"error":{"code":"unavailable","message":"down"}}`))
		case "ghcr.io/eshu-hq/badjson:v1.0.0":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{not json`))
		case "ghcr.io/eshu-hq/huge:v1.0.0":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":{"identities":[{"identity_id":"` + strings.Repeat("x", 2048) + `"}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	resolver := APIContainerImageResolver(APIImageClientConfig{
		BaseURL:          srv.URL,
		APIKey:           "C4N4RY-token",
		HTTPClient:       srv.Client(),
		MaxResponseBytes: 512,
	})

	doc := DocumentInput{Path: "README.md"}

	got := resolver(doc, "ghcr.io/eshu-hq/api:v1.0.0")
	if !got.Supported || !got.Exists {
		t.Fatalf("existing image = %+v, want supported+exists", got)
	}
	// Second lookup must be memoized.
	gotAgain := resolver(doc, "ghcr.io/eshu-hq/api:v1.0.0")
	if gotAgain != got || hits.Load() != 1 {
		t.Fatalf("memoization failed: got=%+v hits=%d", gotAgain, hits.Load())
	}

	absent := resolver(doc, "ghcr.io/eshu-hq/absent:v1.0.0")
	if !absent.Supported || absent.Exists {
		t.Fatalf("absent image = %+v, want supported+!exists", absent)
	}

	for _, ref := range []string{
		"ghcr.io/eshu-hq/err500:v1.0.0",
		"ghcr.io/eshu-hq/errenv:v1.0.0",
		"ghcr.io/eshu-hq/badjson:v1.0.0",
		"ghcr.io/eshu-hq/huge:v1.0.0",
	} {
		res := resolver(doc, ref)
		if res.Supported {
			t.Fatalf("image %s = %+v, want unsupported (missing_evidence)", ref, res)
		}
	}

	// Empty baseURL or invalid image ref degrades to unsupported.
	emptyResolver := APIContainerImageResolver(APIImageClientConfig{})
	if res := emptyResolver(doc, "ghcr.io/eshu-hq/api:v1.0.0"); res.Supported {
		t.Fatalf("empty baseURL = %+v, want unsupported", res)
	}
	if res := resolver(doc, "not-an-image"); res.Supported {
		t.Fatalf("invalid image = %+v, want unsupported", res)
	}
}
