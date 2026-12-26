// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package jsonwrite owns the one way CLI commands serialize their canonical
// JSON envelope: two-space indent, HTML escaping off, trailing newline from
// Encode.
//
// Six call sites carried byte-identical copies (cmd/eshu scan and trace, the
// change, component, playbooks, and vulnscan renderers) because package main
// cannot be imported. The copies were pinned pairwise by a token-identity
// test, which is the guard this package replaces: one writer, imported by
// all six, so output parity holds structurally instead of by lockstep.
package jsonwrite
