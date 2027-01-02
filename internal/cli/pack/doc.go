// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package pack implements the offline and HTTP-only logic behind `eshu pack`
// (`validate`, `test`, and `diff`) using github.com/eshu-hq/eshu-sdk/rulepack.
//
// Validation, six-cell conformance testing, and fixture-based diffing run
// completely offline with zero database or Docker dependencies. Live
// shadow-plan diffs talk exclusively to the Eshu HTTP API over
// POST /api/v0/rule-packs/diff.
package pack
