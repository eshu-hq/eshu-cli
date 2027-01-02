// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"

	cliregistry "github.com/eshu-hq/eshu-cli/internal/cli/registry"
	"github.com/spf13/cobra"
)

func newRegistryCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "registry",
		Short: "Verify and search community extension registries",
	}

	verifyCmd := &cobra.Command{
		Use:   "verify <index>",
		Short: "Verify a community extension index file offline",
		Args:  cobra.ExactArgs(1),
		RunE:  runRegistryVerify,
	}
	verifyCmd.Flags().Bool("json", false, "Write verification result as JSON")

	searchCmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Search entries in a community extension index file or URL",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runRegistrySearch,
	}
	searchCmd.Flags().String("index", "", "Path or HTTP(S) URL of the community extension index (defaults to ESHU_REGISTRY_INDEX)")
	searchCmd.Flags().String("type", "", "Filter by component type: collector, rule_pack, or reducer")
	searchCmd.Flags().String("channel", "", "Filter by lifecycle channel")
	searchCmd.Flags().String("publisher", "", "Filter by publisher")
	searchCmd.Flags().Bool("json", false, "Write matching entries as JSON")

	cmd.AddCommand(verifyCmd, searchCmd)
	return cmd
}

func init() {
	rootCmd.AddCommand(newRegistryCommand())
}

func runRegistryVerify(cmd *cobra.Command, args []string) error {
	jsonOutput, _ := cmd.Flags().GetBool("json")
	return cliregistry.RunVerify(cmd.OutOrStdout(), jsonOutput, args[0])
}

func runRegistrySearch(cmd *cobra.Command, args []string) error {
	indexSource, _ := cmd.Flags().GetString("index")
	compType, _ := cmd.Flags().GetString("type")
	channel, _ := cmd.Flags().GetString("channel")
	publisher, _ := cmd.Flags().GetString("publisher")
	jsonOutput, _ := cmd.Flags().GetBool("json")

	query := ""
	if len(args) > 0 {
		query = args[0]
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	result, err := cliregistry.Search(ctx, cliregistry.SearchOptions{
		IndexSource: indexSource,
		Query:       query,
		Type:        compType,
		Channel:     channel,
		Publisher:   publisher,
	})
	if err != nil {
		return err
	}
	return cliregistry.RenderSearch(cmd.OutOrStdout(), jsonOutput, result)
}
