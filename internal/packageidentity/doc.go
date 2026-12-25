// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package packageidentity holds the ASCII case-folding slice used by
// internal/vulnerabilityparity to normalize package identifiers without
// Unicode lookalike collisions (#9584).
//
// Provenance: ported from eshu-hq/eshu go/internal/packageidentity/fold.go at
// pre-retirement commit a61cf18e7d~1 (Refs eshu-hq/eshu#13290).
package packageidentity
