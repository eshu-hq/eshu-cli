// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"fmt"
	"strings"

	clipack "github.com/eshu-hq/eshu-cli/internal/cli/pack"
	"github.com/spf13/cobra"
)

func newPackCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pack",
		Short: "Validate, test, and diff correlation rule packs",
	}

	validateCmd := &cobra.Command{
		Use:   "validate <path>",
		Short: "Validate a correlation rule pack file or directory offline",
		Args:  cobra.ExactArgs(1),
		RunE:  runPackValidate,
	}
	validateCmd.Flags().String("manifest", "", "Optional rule-pack manifest YAML to verify against the pack")
	validateCmd.Flags().Bool("json", false, "Write validation report as JSON")

	testCmd := &cobra.Command{
		Use:   "test [path]",
		Short: "Run the offline six-cell correlation-DSL conformance suite",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runPackTest,
	}
	testCmd.Flags().String("fixtures", "", "Path to a conformance fixtures file or directory")
	testCmd.Flags().String("shard", "", "Optional 1-based cell shard in k/n format (for example 1/3)")
	testCmd.Flags().Bool("list-cells", false, "Print the ordered conformance cell names and exit")
	testCmd.Flags().Bool("json", false, "Write conformance report as JSON")

	diffCmd := &cobra.Command{
		Use:   "diff <path>",
		Short: "Diff correlation pack output offline against facts or remotely via HTTP",
		Args:  cobra.ExactArgs(1),
		RunE:  runPackDiff,
	}
	diffCmd.Flags().String("facts", "", "Local YAML or JSON facts file for offline diffing")
	diffCmd.Flags().String("baseline", "", "Optional baseline pack YAML/JSON file to compare against")
	diffCmd.Flags().Bool("json", false, "Write diff report as JSON")
	addRemoteFlags(diffCmd)

	cmd.AddCommand(validateCmd, testCmd, diffCmd)
	return cmd
}

func init() {
	rootCmd.AddCommand(newPackCommand())
}

func runPackValidate(cmd *cobra.Command, args []string) error {
	manifestPath, _ := cmd.Flags().GetString("manifest")
	jsonOutput, _ := cmd.Flags().GetBool("json")

	report, err := clipack.Validate(clipack.ValidateOptions{
		Path:         args[0],
		ManifestPath: manifestPath,
	})
	if len(report.Packs) > 0 || report.Manifest != nil {
		if renderErr := clipack.RenderValidate(cmd.OutOrStdout(), jsonOutput, report); renderErr != nil {
			return renderErr
		}
	}
	return err
}

func runPackTest(cmd *cobra.Command, args []string) error {
	fixturesPath, _ := cmd.Flags().GetString("fixtures")
	shard, _ := cmd.Flags().GetString("shard")
	listCells, _ := cmd.Flags().GetBool("list-cells")
	jsonOutput, _ := cmd.Flags().GetBool("json")

	if listCells {
		return clipack.ListCells(cmd.OutOrStdout(), jsonOutput, shard)
	}
	if len(args) != 1 {
		return fmt.Errorf("accepts 1 arg(s), received %d (pass <path> or --list-cells)", len(args))
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	report, err := clipack.RunTest(ctx, clipack.TestOptions{
		PackPath:     args[0],
		FixturesPath: fixturesPath,
		Shard:        shard,
	})
	if len(report.Checks) > 0 {
		if renderErr := clipack.RenderTestReport(cmd.OutOrStdout(), jsonOutput, report); renderErr != nil {
			return renderErr
		}
	}
	return err
}

func runPackDiff(cmd *cobra.Command, args []string) error {
	factsPath, _ := cmd.Flags().GetString("facts")
	baselinePath, _ := cmd.Flags().GetString("baseline")
	jsonOutput, _ := cmd.Flags().GetBool("json")
	serviceURL, _ := cmd.Flags().GetString("service-url")

	hasFacts := strings.TrimSpace(factsPath) != ""
	hasServiceFlag := cmd.Flags().Changed("service-url") && strings.TrimSpace(serviceURL) != ""
	if hasFacts && hasServiceFlag {
		return fmt.Errorf("--facts and --service-url are mutually exclusive; use --facts for offline diff or --service-url for remote HTTP shadow-plan diff")
	}

	if hasFacts {
		report, err := clipack.DiffOffline(clipack.OfflineDiffOptions{
			PackPath:     args[0],
			BaselinePath: baselinePath,
			FactsPath:    factsPath,
		})
		if err != nil {
			return err
		}
		return clipack.RenderDiff(cmd.OutOrStdout(), jsonOutput, report)
	}

	res, err := clipack.DiffRemote(apiClientFromCmd(cmd), clipack.RemoteDiffOptions{
		PackPath:     args[0],
		BaselinePath: baselinePath,
	})
	if err != nil {
		return err
	}
	return clipack.RenderRemoteDiff(cmd.OutOrStdout(), jsonOutput, res)
}
