// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eshu-hq/eshu-cli/internal/cli/docsverify"
)

const docsTruthFileEnvVar = "ESHU_DOCS_TRUTH_FILE"

type docsVerifyFlags struct {
	verify     docsverify.VerifyOptions
	failOn     []string
	jsonOutput bool
}

func init() {
	rootCmd.AddCommand(newDocsCommand())
}

func newDocsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Verify and inspect documentation truth",
	}
	cmd.AddCommand(newDocsVerifyCommand())
	return cmd
}

func newDocsVerifyCommand() *cobra.Command {
	return newDocsVerifyCommandWithDeps(defaultDocsVerifyDeps())
}

func newDocsVerifyCommandWithDeps(deps docsverify.Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify [path]",
		Short: "Verify documentation claims against Eshu truth sources",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDocsVerifyWithDeps(cmd, args, deps)
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.Flags().Int("limit", 50, "Maximum documentation files to scan")
	cmd.Flags().Int("max-document-bytes", 256*1024, "Maximum bytes to read from each documentation file")
	cmd.Flags().String("fail-on", docsverify.VerificationStatusContradicted, "Comma-separated finding statuses that should fail the command")
	cmd.Flags().String("scope", "", "Documentation verification scope identifier")
	cmd.Flags().String("image-truth", "auto", "Container image truth source: auto, local, or api")
	cmd.Flags().String("truth-file", "", "Path to docs-truth-surface.v1.json override (or set ESHU_DOCS_TRUTH_FILE)")
	cmd.Flags().Bool("persist", false, "Unsupported in eshu-cli: persisting findings to Postgres stays core-internal")
	cmd.Flags().Bool("json", false, "Write documentation verification as JSON")
	addRemoteFlags(cmd)
	return cmd
}

func runDocsVerifyWithDeps(cmd *cobra.Command, args []string, deps docsverify.Deps) error {
	flags, err := docsVerifyFlagsFromCommand(cmd, args)
	if err != nil {
		return err
	}
	flags.verify.ImageTruth = effectiveDocsVerifyImageTruth(cmd, flags.verify.ImageTruth)
	if deps.ContainerImageResolver == nil {
		deps.ContainerImageResolver = docsVerifyContainerImageResolver(cmd, flags.verify)
	}
	result, err := docsverify.Verify(cmd.Context(), flags.verify, deps)
	if err != nil {
		return err
	}
	exitErr := docsVerifyFailure(flags.failOn, result.Verification)
	envelope := docsverify.NewEnvelope(result.Verification, exitErr)
	return writeDocsVerifyOutput(cmd, flags, result.Verification, envelope, exitErr)
}

func writeDocsVerifyOutput(
	cmd *cobra.Command,
	flags docsVerifyFlags,
	result docsverify.VerificationResult,
	envelope docsverify.Envelope,
	exitErr error,
) error {
	if flags.jsonOutput {
		if err := docsverify.WriteJSON(cmd.OutOrStdout(), envelope); err != nil {
			return err
		}
		return exitErr
	}
	if err := docsverify.RenderText(cmd.OutOrStdout(), result); err != nil {
		return err
	}
	return exitErr
}

func docsVerifyFlagsFromCommand(cmd *cobra.Command, args []string) (docsVerifyFlags, error) {
	persist, err := cmd.Flags().GetBool("persist")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	if persist {
		return docsVerifyFlags{}, commandExitError{
			message: "--persist writes documentation findings to Postgres and stays core-internal; run eshu docs verify without --persist in eshu-cli",
			code:    2,
		}
	}
	limit, err := cmd.Flags().GetInt("limit")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	maxBytes, err := cmd.Flags().GetInt("max-document-bytes")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	failOn, err := cmd.Flags().GetString("fail-on")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	jsonOutput, err := cmd.Flags().GetBool("json")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	scopeID, err := cmd.Flags().GetString("scope")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	imageTruth, err := cmd.Flags().GetString("image-truth")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	truthFile, err := cmd.Flags().GetString("truth-file")
	if err != nil {
		return docsVerifyFlags{}, err
	}
	if strings.TrimSpace(truthFile) == "" {
		truthFile = strings.TrimSpace(os.Getenv(docsTruthFileEnvVar))
	}

	imageTruth = docsverify.NormalizeImageTruthMode(imageTruth)
	switch imageTruth {
	case "auto", "local", "api":
	default:
		return docsVerifyFlags{}, commandExitError{message: "--image-truth must be auto, local, or api", code: 2}
	}
	if imageTruth == "api" && !docsVerifyRemoteImageTruthConfigured(cmd) {
		return docsVerifyFlags{}, commandExitError{
			message: "--image-truth api requires --service-url, --profile, or ESHU_SERVICE_URL",
			code:    2,
		}
	}
	failOnStatuses, err := parseDocsVerifyFailOn(failOn)
	if err != nil {
		return docsVerifyFlags{}, err
	}
	path := "."
	if len(args) > 0 {
		path = args[0]
	}
	if limit <= 0 {
		return docsVerifyFlags{}, commandExitError{message: "--limit must be greater than 0", code: 2}
	}
	if maxBytes <= 0 {
		return docsVerifyFlags{}, commandExitError{message: "--max-document-bytes must be greater than 0", code: 2}
	}
	return docsVerifyFlags{
		verify: docsverify.VerifyOptions{
			Path:             path,
			Limit:            limit,
			MaxDocumentBytes: maxBytes,
			ImageTruth:       imageTruth,
			TruthFile:        truthFile,
			Scope:            scopeID,
		},
		failOn:     failOnStatuses,
		jsonOutput: jsonOutput,
	}, nil
}

func parseDocsVerifyFailOn(raw string) ([]string, error) {
	parts := splitCSV(raw)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		status := strings.ToLower(part)
		switch status {
		case docsverify.VerificationStatusValid,
			docsverify.VerificationStatusContradicted,
			docsverify.VerificationStatusMissingEvidence,
			docsverify.VerificationStatusUnsupportedClaimType:
			out = append(out, status)
		default:
			return nil, commandExitError{
				message: "--fail-on status " + part + " is unsupported; valid values are valid, contradicted, missing_evidence, unsupported_claim_type",
				code:    2,
			}
		}
	}
	return out, nil
}

func docsVerifyFailure(failOn []string, result docsverify.VerificationResult) error {
	statuses := map[string]struct{}{}
	for _, status := range failOn {
		statuses[status] = struct{}{}
	}
	for _, finding := range result.Findings {
		if _, ok := statuses[finding.Status]; ok {
			return commandExitError{
				message: "documentation verification has " + finding.Status + " findings",
				code:    1,
			}
		}
	}
	return nil
}

func defaultDocsVerifyDeps() docsverify.Deps {
	return docsverify.Deps{
		CommandTruth: func() []docsverify.CommandTruth { return commandTruthFromCobra(rootCmd) },
		Now:          func() time.Time { return time.Now().UTC() },
	}
}

func commandTruthFromCobra(root *cobra.Command) []docsverify.CommandTruth {
	out := []docsverify.CommandTruth{}
	var walk func(*cobra.Command, []string)
	walk = func(cmd *cobra.Command, prefix []string) {
		for _, child := range cmd.Commands() {
			if child.Hidden {
				continue
			}
			fields := strings.Fields(child.Use)
			if len(fields) == 0 {
				continue
			}
			name := fields[0]
			if len(prefix) == 0 && (name == "help" || name == "completion") {
				continue
			}
			path := append(append([]string{}, prefix...), name)
			out = append(out, docsverify.CommandTruth{
				Path:       path,
				AllowsArgs: len(fields) > 1,
			})
			walk(child, path)
		}
	}
	walk(root, nil)
	return out
}

func splitCSV(value string) []string {
	parts := []string{}
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func docsVerifyContainerImageResolver(cmd *cobra.Command, opts docsverify.VerifyOptions) docsverify.ContainerImageResolver {
	if opts.ImageTruth == "api" {
		client := apiClientFromRemoteFlags(cmd)
		return docsverify.APIContainerImageResolver(docsverify.APIImageClientConfig{
			BaseURL:    client.BaseURL,
			APIKey:     client.APIKey,
			HTTPClient: client.HTTPClient,
		})
	}
	return docsverify.LocalContainerImageResolver(opts.Path)
}

func effectiveDocsVerifyImageTruth(cmd *cobra.Command, mode string) string {
	mode = docsverify.NormalizeImageTruthMode(mode)
	if mode == "auto" {
		if docsVerifyRemoteImageTruthConfigured(cmd) {
			return "api"
		}
		return "local"
	}
	return mode
}

func docsVerifyRemoteImageTruthConfigured(cmd *cobra.Command) bool {
	for _, name := range []string{"service-url", "api-key", "profile"} {
		if flag := cmd.Flags().Lookup(name); flag != nil && flag.Changed && strings.TrimSpace(flag.Value.String()) != "" {
			return true
		}
	}
	return strings.TrimSpace(os.Getenv("ESHU_SERVICE_URL")) != "" ||
		strings.TrimSpace(os.Getenv("ESHU_API_KEY")) != ""
}

func apiClientFromRemoteFlags(cmd *cobra.Command) *APIClient {
	return NewAPIClient(
		docsVerifyRemoteFlagValue(cmd, "service-url"),
		docsVerifyRemoteFlagValue(cmd, "api-key"),
		docsVerifyRemoteFlagValue(cmd, "profile"),
	)
}

func docsVerifyRemoteFlagValue(cmd *cobra.Command, name string) string {
	if flag := cmd.Flags().Lookup(name); flag != nil {
		return flag.Value.String()
	}
	return ""
}
