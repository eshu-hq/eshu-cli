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

func init() {
	for _, s := range coreRetainedStubs {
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
