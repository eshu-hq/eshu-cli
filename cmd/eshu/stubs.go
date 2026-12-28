// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"github.com/spf13/cobra"
)

// adminStubGuidance redirects `eshu admin`: core Postgres operations live in
// the separate eshu-admin CLI.
const adminStubGuidance = "Admin operations (core Postgres repair) live in the separate " +
	"eshu-admin CLI (the core Postgres ops CLI). Install and run eshu-admin instead."

// retiredLocalModeGuidance redirects graph/watch/w: the embedded-Postgres
// local mode behind those launchers is retired. The supported local paths
// are the eshu-local SQLite code graph (`eshu local`, delegating to the
// eshu-local companion) and the Docker Compose stack (`eshu demo up`).
const retiredLocalModeGuidance = "The embedded-Postgres local mode is retired. " +
	"Use 'eshu local' for the local SQLite code graph (via the eshu-local companion), " +
	"or 'eshu demo up' for the Docker Compose stack."

type stubFamily struct {
	use      string
	short    string
	guidance string
}

// coreRetainedStubs are the RETAIN families that remain stubs in eshu-cli:
// admin redirects to eshu-admin; graph/watch/w redirect to the retired
// local-mode guidance above.
var coreRetainedStubs = []stubFamily{
	{"graph", "STUB: embedded-Postgres local mode retired; use eshu local or eshu demo up", retiredLocalModeGuidance},
	{"watch", "STUB: embedded-Postgres local mode retired; use eshu local or eshu demo up", retiredLocalModeGuidance},
	{"w", "STUB: embedded-Postgres local mode retired; use eshu local or eshu demo up", retiredLocalModeGuidance},
	{"admin", "STUB: core Postgres ops live in eshu-admin", adminStubGuidance},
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
