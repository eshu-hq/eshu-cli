// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package traceprop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
)

const (
	// HeaderTraceparent is the canonical HTTP header name for W3C traceparent.
	HeaderTraceparent = "Traceparent"
	// HeaderTracestate is the canonical HTTP header name for W3C tracestate.
	HeaderTracestate = "Tracestate"
	// EnvTraceparent is the environment variable carrying an upstream W3C traceparent.
	EnvTraceparent = "TRACEPARENT"
	// EnvTracestate is the environment variable carrying an upstream W3C tracestate.
	EnvTracestate = "TRACESTATE"
)

// Context holds a validated W3C Trace Context pair.
type Context struct {
	Traceparent string
	Tracestate  string
}

type ctxKey struct{}

// WithContext returns a child context carrying tc when tc.Traceparent is a
// valid W3C traceparent. If tc.Traceparent is invalid, ctx is returned
// unchanged.
func WithContext(ctx context.Context, tc Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	tp, ok := ParseTraceparent(tc.Traceparent)
	if !ok {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, Context{
		Traceparent: tp,
		Tracestate:  SanitizeTracestate(tc.Tracestate),
	})
}

// FromContext returns the validated W3C Trace Context stored in ctx, if any.
func FromContext(ctx context.Context) (Context, bool) {
	if ctx == nil {
		return Context{}, false
	}
	tc, ok := ctx.Value(ctxKey{}).(Context)
	if !ok || tc.Traceparent == "" {
		return Context{}, false
	}
	return tc, true
}

// ParseTraceparent validates and trims raw according to W3C Trace Context
// rules: "<version>-<trace-id>-<parent-id>-<trace-flags>" with lowercase hex,
// version != "ff", non-zero 32-hex trace-id, non-zero 16-hex parent-id, and
// 2-hex trace-flags. Version "00" requires exactly four dash-separated fields;
// future versions require every additional dash-separated segment to be
// non-empty and reject invalid HTTP header control bytes.
func ParseTraceparent(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || hasInvalidHeaderCTL(trimmed) {
		return "", false
	}
	parts := strings.Split(trimmed, "-")
	if len(parts) < 4 {
		return "", false
	}
	version, traceID, parentID, flags := parts[0], parts[1], parts[2], parts[3]
	if !isLowerHex(version, 2) || version == "ff" {
		return "", false
	}
	if version == "00" && len(parts) != 4 {
		return "", false
	}
	for _, extra := range parts[4:] {
		if extra == "" {
			return "", false
		}
	}
	if !isLowerHex(traceID, 32) || isAllZero(traceID) {
		return "", false
	}
	if !isLowerHex(parentID, 16) || isAllZero(parentID) {
		return "", false
	}
	if !isLowerHex(flags, 2) {
		return "", false
	}
	return trimmed, true
}

// SanitizeTracestate trims whitespace and rejects values containing ASCII
// control bytes other than horizontal tab (0x00-0x1f except '\t', plus 0x7f)
// so header injection and invalid net/http header values cannot occur.
func SanitizeTracestate(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || hasInvalidHeaderCTL(trimmed) {
		return ""
	}
	return trimmed
}

// GenerateTraceparent mints a fresh W3C version-00 sampled traceparent
// ("00-<32-hex-trace-id>-<16-hex-span-id>-01") using crypto/rand.
func GenerateTraceparent() string {
	var traceID [16]byte
	var spanID [8]byte
	fillNonZero(traceID[:])
	fillNonZero(spanID[:])
	return "00-" + hex.EncodeToString(traceID[:]) + "-" + hex.EncodeToString(spanID[:]) + "-01"
}

// Resolve selects the outbound W3C Trace Context for ctx: first FromContext,
// then ambient TRACEPARENT (with optional TRACESTATE), and otherwise a freshly
// generated traceparent with empty Tracestate.
func Resolve(ctx context.Context) Context {
	if tc, ok := FromContext(ctx); ok {
		return tc
	}
	if tp, ok := ParseTraceparent(os.Getenv(EnvTraceparent)); ok {
		return Context{
			Traceparent: tp,
			Tracestate:  SanitizeTracestate(os.Getenv(EnvTracestate)),
		}
	}
	return Context{Traceparent: GenerateTraceparent()}
}

// InjectRequest sets W3C traceparent (and tracestate when present) on req
// unless req already carries a Traceparent header.
func InjectRequest(req *http.Request) {
	if req == nil {
		return
	}
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	if req.Header.Get(HeaderTraceparent) != "" {
		return
	}
	tc := Resolve(req.Context())
	req.Header.Set(HeaderTraceparent, tc.Traceparent)
	if tc.Tracestate != "" && req.Header.Get(HeaderTracestate) == "" {
		req.Header.Set(HeaderTracestate, tc.Tracestate)
	}
}

// Transport is an http.RoundTripper that injects W3C Trace Context headers
// onto cloned outbound requests without mutating the caller's request.
type Transport struct {
	Base http.RoundTripper
}

// NewTransport wraps base so every outbound request carries a valid W3C
// traceparent (and tracestate when available). A nil base defaults to
// http.DefaultTransport. Wrapping an existing *Transport returns it unchanged.
func NewTransport(base http.RoundTripper) http.RoundTripper {
	if existing, ok := base.(*Transport); ok {
		return existing
	}
	return &Transport{Base: base}
}

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	cloned := req.Clone(req.Context())
	InjectRequest(cloned)
	return base.RoundTrip(cloned)
}

func fillNonZero(buf []byte) {
	for {
		_, _ = rand.Read(buf)
		for _, b := range buf {
			if b != 0 {
				return
			}
		}
	}
}

func isLowerHex(s string, wantLen int) bool {
	if len(s) != wantLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func hasInvalidHeaderCTL(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < 0x20 && b != '\t') || b == 0x7f {
			return true
		}
	}
	return false
}

func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}
