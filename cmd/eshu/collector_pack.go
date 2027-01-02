// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"fmt"

	clicollectorpack "github.com/eshu-hq/eshu-cli/internal/cli/collectorpack"
	"github.com/spf13/cobra"
)

func newCollectorPackCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "collector-pack",
		Short: "Validate and test collector packs offline",
	}

	validateCmd := &cobra.Command{
		Use:   "validate <path>",
		Short: "Validate a collector pack file or directory offline",
		Args:  cobra.ExactArgs(1),
		RunE:  runCollectorPackValidate,
	}
	validateCmd.Flags().Bool("json", false, "Write validation report as JSON")

	testCmd := &cobra.Command{
		Use:   "test [path]",
		Short: "Run the offline six-cell collector-pack conformance suite",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runCollectorPackTest,
	}
	testCmd.Flags().String("fixtures", "", "Path to a conformance fixtures file or directory")
	testCmd.Flags().String("shard", "", "Optional 1-based cell shard in k/n format (for example 1/3)")
	testCmd.Flags().Bool("list-cells", false, "Print the ordered conformance cell names and exit")
	testCmd.Flags().Bool("json", false, "Write conformance report as JSON")

	cmd.AddCommand(validateCmd, testCmd)
	return cmd
}

func init() {
	rootCmd.AddCommand(newCollectorPackCommand())
}

func runCollectorPackValidate(cmd *cobra.Command, args []string) error {
	jsonOutput, _ := cmd.Flags().GetBool("json")

	report, err := clicollectorpack.Validate(clicollectorpack.ValidateOptions{
		Path: args[0],
	})
	if len(report.Packs) > 0 {
		if renderErr := clicollectorpack.RenderValidate(cmd.OutOrStdout(), jsonOutput, report); renderErr != nil {
			return renderErr
		}
	}
	return err
}

func runCollectorPackTest(cmd *cobra.Command, args []string) error {
	fixturesPath, _ := cmd.Flags().GetString("fixtures")
	shard, _ := cmd.Flags().GetString("shard")
	listCells, _ := cmd.Flags().GetBool("list-cells")
	jsonOutput, _ := cmd.Flags().GetBool("json")

	if listCells {
		return clicollectorpack.ListCells(cmd.OutOrStdout(), jsonOutput, shard)
	}
	if len(args) != 1 {
		return fmt.Errorf("accepts 1 arg(s), received %d (pass <path> or --list-cells)", len(args))
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	report, err := clicollectorpack.RunTest(ctx, clicollectorpack.TestOptions{
		Path:         args[0],
		FixturesPath: fixturesPath,
		Shard:        shard,
	})
	if len(report.Checks) > 0 {
		if renderErr := clicollectorpack.RenderTestReport(cmd.OutOrStdout(), jsonOutput, report); renderErr != nil {
			return renderErr
		}
	}
	return err
}
