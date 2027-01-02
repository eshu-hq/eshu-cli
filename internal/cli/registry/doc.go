// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package registry implements the offline verification and read-only search
// logic behind `eshu registry verify`, `eshu registry search`, and
// `eshu component index verify` using github.com/eshu-hq/eshu-sdk/registry.
//
// Local file reads and HTTP/HTTPS fetches are strictly bounded by
// registry.MaxIndexBytes, propagate W3C trace headers over stdlib net/http,
// and redact URL credentials before formatting operator-facing output.
package registry
