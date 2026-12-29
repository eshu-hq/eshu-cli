// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package traceprop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

var w3cV00Pattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-01$`)

func TestParseTraceparent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		raw    string
		want   string
		wantOK bool
	}{
		{
			name:   "valid v00 sampled",
			raw:    "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
			want:   "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
			wantOK: true,
		},
		{
			name:   "valid v00 trimmed",
			raw:    "  00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00  ",
			want:   "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00",
			wantOK: true,
		},
		{
			name:   "valid future version with trailing fields",
			raw:    "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra",
			want:   "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra",
			wantOK: true,
		},
		{
			name:   "valid future version with multiple trailing fields",
			raw:    "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra-more",
			want:   "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra-more",
			wantOK: true,
		},
		{name: "empty", raw: "", wantOK: false},
		{name: "newline injection", raw: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01\r\nX: y", wantOK: false},
		{name: "future version empty trailing segment", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-", wantOK: false},
		{name: "future version empty middle segment", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01--extra", wantOK: false},
		{name: "future version trailing dash after extra", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra-", wantOK: false},
		{name: "future version NUL CTL rejected", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-ext\x00", wantOK: false},
		{name: "future version unit separator CTL rejected", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-ext\x1f", wantOK: false},
		{name: "future version DEL CTL rejected", raw: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-ext\x7f", wantOK: false},
		{name: "too few fields", raw: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7", wantOK: false},
		{name: "v00 extra fields", raw: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra", wantOK: false},
		{name: "version ff invalid", raw: "ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", wantOK: false},
		{name: "uppercase hex rejected", raw: "00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01", wantOK: false},
		{name: "all-zero trace id", raw: "00-00000000000000000000000000000000-00f067aa0ba902b7-01", wantOK: false},
		{name: "all-zero parent id", raw: "00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01", wantOK: false},
		{name: "short trace id", raw: "00-4bf92f35-00f067aa0ba902b7-01", wantOK: false},
		{name: "bad flags", raw: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-zz", wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := ParseTraceparent(tc.raw)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("ParseTraceparent(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestSanitizeTracestate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "trimmed valid value",
			raw:  "  congo=t61rcWkgMzE,rojo=00f067aa0ba902b7  ",
			want: "congo=t61rcWkgMzE,rojo=00f067aa0ba902b7",
		},
		{
			name: "horizontal tab allowed",
			raw:  "congo=1,\trojo=2",
			want: "congo=1,\trojo=2",
		},
		{name: "empty", raw: "", want: ""},
		{name: "CRLF injection", raw: "vendor=1\r\nEvil: true", want: ""},
		{name: "NUL byte rejected", raw: "vendor=1\x00extra", want: ""},
		{name: "0x1f CTL rejected", raw: "vendor=1\x1fextra", want: ""},
		{name: "DEL 0x7f CTL rejected", raw: "vendor=1\x7f", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := SanitizeTracestate(tc.raw); got != tc.want {
				t.Fatalf("SanitizeTracestate(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestGenerateTraceparent(t *testing.T) {
	t.Parallel()

	a := GenerateTraceparent()
	b := GenerateTraceparent()
	if !w3cV00Pattern.MatchString(a) {
		t.Fatalf("GenerateTraceparent() = %q, want pattern %s", a, w3cV00Pattern)
	}
	if _, ok := ParseTraceparent(a); !ok {
		t.Fatalf("GenerateTraceparent() = %q failed ParseTraceparent", a)
	}
	if a == b {
		t.Fatalf("GenerateTraceparent() returned identical value twice: %q", a)
	}
}

func TestWithContextAndFromContext(t *testing.T) {
	t.Parallel()

	const validTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

	if _, ok := FromContext(context.TODO()); ok {
		t.Fatal("FromContext(empty) = ok, want false")
	}
	// Verify nil-context safety explicitly.
	if _, ok := FromContext(nil); ok { //nolint:staticcheck // deliberate nil-context contract test
		t.Fatal("FromContext(nil) = ok, want false")
	}

	ctx := WithContext(nil, Context{Traceparent: validTP, Tracestate: "  vendor=abc  "}) //nolint:staticcheck // deliberate nil-context contract test
	got, ok := FromContext(ctx)
	if !ok {
		t.Fatal("FromContext(WithContext) = false, want true")
	}
	if got.Traceparent != validTP || got.Tracestate != "vendor=abc" {
		t.Fatalf("FromContext = %+v, want tp=%q ts=vendor=abc", got, validTP)
	}

	// Invalid traceparent leaves context unchanged.
	unchanged := WithContext(context.Background(), Context{Traceparent: "not-valid", Tracestate: "vendor=abc"})
	if _, ok := FromContext(unchanged); ok {
		t.Fatal("WithContext stored invalid traceparent")
	}
}

func TestResolvePrecedence(t *testing.T) {
	const (
		envTP = "00-11111111111111111111111111111111-2222222222222222-01"
		ctxTP = "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-01"
	)

	t.Run("context beats env", func(t *testing.T) {
		t.Setenv(EnvTraceparent, envTP)
		t.Setenv(EnvTracestate, "env=1")
		ctx := WithContext(context.Background(), Context{Traceparent: ctxTP, Tracestate: "ctx=1"})
		got := Resolve(ctx)
		if got.Traceparent != ctxTP || got.Tracestate != "ctx=1" {
			t.Fatalf("Resolve(ctx) = %+v, want ctx values", got)
		}
	})

	t.Run("env used when context empty", func(t *testing.T) {
		t.Setenv(EnvTraceparent, envTP)
		t.Setenv(EnvTracestate, "rojo=00f067aa0ba902b7")
		got := Resolve(context.Background())
		if got.Traceparent != envTP || got.Tracestate != "rojo=00f067aa0ba902b7" {
			t.Fatalf("Resolve(env) = %+v, want env values", got)
		}
	})

	t.Run("invalid env generates fresh and drops ambient tracestate", func(t *testing.T) {
		t.Setenv(EnvTraceparent, "bad-value")
		t.Setenv(EnvTracestate, "stale=vendor")
		got := Resolve(context.Background())
		if !w3cV00Pattern.MatchString(got.Traceparent) {
			t.Fatalf("Resolve(invalid env) traceparent = %q, want valid generated v00", got.Traceparent)
		}
		if got.Tracestate != "" {
			t.Fatalf("Resolve(invalid env) tracestate = %q, want empty", got.Tracestate)
		}
	})

	t.Run("unset env generates fresh and drops ambient tracestate", func(t *testing.T) {
		t.Setenv(EnvTraceparent, "")
		t.Setenv(EnvTracestate, "stale=vendor")
		got := Resolve(context.Background())
		if !w3cV00Pattern.MatchString(got.Traceparent) {
			t.Fatalf("Resolve(unset env) traceparent = %q, want valid generated v00", got.Traceparent)
		}
		if got.Tracestate != "" {
			t.Fatalf("Resolve(unset env) tracestate = %q, want empty", got.Tracestate)
		}
	})
}

func TestInjectRequestAndTransport(t *testing.T) {
	const (
		envTP      = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
		explicitTP = "00-99999999999999999999999999999999-8888888888888888-01"
	)

	// Nil safety and nil Header map initialization.
	InjectRequest(nil)
	bareReq := &http.Request{}
	InjectRequest(bareReq)
	if _, ok := ParseTraceparent(bareReq.Header.Get(HeaderTraceparent)); !ok {
		t.Fatalf("bare request Traceparent = %q, want valid", bareReq.Header.Get(HeaderTraceparent))
	}

	// Explicit Traceparent header is preserved.
	explicitReq := httptest.NewRequest(http.MethodGet, "http://example.test/health", nil)
	explicitReq.Header.Set(HeaderTraceparent, explicitTP)
	t.Setenv(EnvTraceparent, envTP)
	InjectRequest(explicitReq)
	if got := explicitReq.Header.Get(HeaderTraceparent); got != explicitTP {
		t.Fatalf("explicit Traceparent overwritten: got %q, want %q", got, explicitTP)
	}

	// Transport injects headers onto cloned request without mutating caller's request.
	var gotTP, gotTS string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTP = r.Header.Get(HeaderTraceparent)
		gotTS = r.Header.Get(HeaderTracestate)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv(EnvTraceparent, envTP)
	t.Setenv(EnvTracestate, "congo=t61rcWkgMzE")

	tr := NewTransport(nil)
	if NewTransport(tr) != tr {
		t.Fatal("NewTransport double-wrapped an existing *Transport")
	}

	client := &http.Client{Transport: tr}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/health", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("client.Do: %v", err)
	}
	_ = resp.Body.Close()

	if gotTP != envTP || gotTS != "congo=t61rcWkgMzE" {
		t.Fatalf("server saw traceparent=%q tracestate=%q, want %q / congo=t61rcWkgMzE", gotTP, gotTS, envTP)
	}
	if req.Header.Get(HeaderTraceparent) != "" {
		t.Fatalf("RoundTrip mutated caller's request headers: %q", req.Header.Get(HeaderTraceparent))
	}
}
