// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package urlredact owns the CLI's FREE-TEXT credential scan: finding a
// credential written as "key=value" or "key: value" inside PROSE.
//
// URL primitives (Query, Authority, CarriesUserinfo, ParseErrorReason, the
// escape readers, and PairSeparators) come from
// github.com/eshu-hq/eshu-sdk/collector/urlredact, which was hoisted from
// this package's freeze copy. This package keeps only what is CLI-specific:
// the prose walk in free_text.go and the shared boundary corpus
// (boundary_cases.go, differential_cases.go) that drives both the prose walk
// and the SDK query walk through the same rows.
package urlredact
