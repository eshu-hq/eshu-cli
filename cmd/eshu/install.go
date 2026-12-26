// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"strings"

	"github.com/spf13/cobra"
)

const installNornicDBRemovedGuidance = "Neo4j is the canonical supported graph backend for deployments " +
	"(use `eshu neo4j setup` or `eshu-deploy` Compose/Helm).\n" +
	"For local single-workspace development, embedded NornicDB is built into the " +
	"core `eshu` binary (`./scripts/install-local-binaries.sh`) with no separate " +
	"install required; explicit process-mode testing remains in the core `eshu` binary."

// newInstallCommand builds the removed `eshu install` command family.
func newInstallCommand() *cobra.Command {
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Removed: Neo4j is the canonical graph backend",
	}
	installCmd.AddCommand(newInstallNornicDBCommand())
	return installCmd
}

// newInstallNornicDBCommand builds the fail-closed `eshu install nornicdb`
// stub. Legacy flags and ArbitraryArgs are retained so scripted invocations
// reach RunE deterministically and receive the Neo4j redirect rather than a
// flag-parse error.
func newInstallNornicDBCommand() *cobra.Command {
	installNornicDBCmd := &cobra.Command{
		Use:   "nornicdb",
		Short: "Removed: NornicDB is not supported for deployment; use Neo4j",
		Long: strings.TrimSpace(`
eshu install nornicdb has been removed.

Neo4j is the canonical supported graph backend for deployments: configure it
with ` + "`eshu neo4j setup`" + ` or deploy the stack with ` + "`eshu-deploy`" + ` (Compose/Helm).

For local single-workspace development, embedded NornicDB is built into the
core ` + "`eshu`" + ` binary (` + "`./scripts/install-local-binaries.sh`" + `) with no separate
install required; explicit process-mode testing remains in the core ` + "`eshu`" + `
binary.
`),
		Args: cobra.ArbitraryArgs,
		RunE: runInstallNornicDB,
	}
	installNornicDBCmd.Flags().String("from", "", "Removed legacy flag (ignored)")
	installNornicDBCmd.Flags().String("sha256", "", "Removed legacy flag (ignored)")
	installNornicDBCmd.Flags().Bool("force", false, "Removed legacy flag (ignored)")
	installNornicDBCmd.Flags().Bool("full", false, "Removed legacy flag (ignored)")
	return installNornicDBCmd
}

func runInstallNornicDB(_ *cobra.Command, _ []string) error {
	return removedCommandError("eshu install nornicdb", installNornicDBRemovedGuidance)
}

func init() {
	rootCmd.AddCommand(newInstallCommand())
}
