// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package traceprop owns outbound W3C Trace Context (traceparent and
// tracestate) propagation for HTTP requests that eshu-cli sends to Eshu API
// and MCP services.
//
// Resolution order for each outbound request:
//
//  1. An explicit Traceparent header already present on the request is left
//     untouched.
//  2. A validated Context attached to req.Context() via WithContext.
//  3. The ambient TRACEPARENT environment variable (plus TRACESTATE when
//     TRACEPARENT is valid and TRACESTATE is non-empty and free of CR/LF).
//  4. A freshly generated W3C version-00 traceparent
//     ("00-<32-hex-trace-id>-<16-hex-span-id>-01") minted with crypto/rand.
//
// Per the W3C Trace Context specification, an invalid or absent TRACEPARENT
// causes ambient TRACESTATE to be ignored so a fresh trace never inherits
// unrelated vendor state.
//
// The package uses only the Go standard library so eshu-cli keeps its minimal
// dependency closure and pure-Go boundary.
package traceprop
