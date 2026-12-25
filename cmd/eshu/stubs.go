// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"github.com/spf13/cobra"
)

// coreStubGuidance redirects commands that remain exclusively in the core
// eshu binary (RETAIN class: admin, graph, watch, w).
const coreStubGuidance = "This family stays in the core eshu binary until its " +
	"Tier-2 contract or core endpoint lands. Run the core binary instead. " +
	"Refs eshu-hq/eshu#8874."

// deferredDocsGuidance explains that `eshu docs` is owned by eshu-cli
// (retired from core v0.1.0+) and is tracked in eshu-hq/eshu#13311.
const deferredDocsGuidance = "This family is owned by eshu-cli (retired from " +
	"core v0.1.0+) and is not yet ported in this release. If you need it today, " +
	"use pinned core pre-release v0.0.3-pre-release-21. Tracked in " +
	"eshu-hq/eshu#13311."

type stubFamily struct {
	use      string
	short    string
	guidance string
}

// coreRetainedStubs are the RETAIN families that remain in the core eshu
// binary and are not ported to eshu-cli.
var coreRetainedStubs = []stubFamily{
	{"graph", "STUB: sidecar lifecycle stays in core", coreStubGuidance},
	{"watch", "STUB: watcher lifecycle stays in core", coreStubGuidance},
	{"w", "STUB: shortcut for watcher lifecycle stays in core", coreStubGuidance},
	{"admin", "STUB: core-only repair stays in core", coreStubGuidance},
}

// deferredExtractStubs are the EXTRACT families owned by eshu-cli (retired
// from core v0.1.0+) that have not yet been ported into this release.
var deferredExtractStubs = []stubFamily{
	{"docs", "STUB: docs verification (not yet ported; see eshu#13311)", deferredDocsGuidance},
}

func init() {
	registerStubs := func(stubs []stubFamily) {
		for _, s := range stubs {
			s := s
			rootCmd.AddCommand(&cobra.Command{
				Use:   s.use,
				Short: s.short,
				RunE: func(cmd *cobra.Command, args []string) error {
					return removedCommandError("eshu "+cmd.Name(), s.guidance)
				},
			})
		}
	}
	registerStubs(coreRetainedStubs)
	registerStubs(deferredExtractStubs)
}
