// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eshu-hq/eshu-cli/internal/cli/procexec"
	"github.com/eshu-hq/eshu-cli/internal/cli/scan"
)

// scanRuntimeFor builds the production scan runtime for a resolved API client.
// Tests replace it to inject fakes. The top-level `eshu scan` command remains
// a deferred EXTRACT stub in stubs.go; these helpers serve `vuln-scan repo`
// and `demo-benchmark`.
var scanRuntimeFor = defaultScanRuntime

func defaultScanRuntime(client *APIClient) scan.Runtime {
	return scan.Runtime{
		Client:          client,
		ServiceURL:      client.BaseURL,
		Environ:         procexec.Environ(),
		LookPath:        exec.LookPath,
		RunBootstrap:    runScanBootstrap,
		FetchStatus:     scan.FetchPipelineStatus,
		FetchQueryProbe: scan.FetchQueryProbe,
	}
}

func runScanBootstrap(ctx context.Context, binary string, args []string, env []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, binary)
	cmd.Args = args
	cmd.Env = env
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func addScanFlags(cmd *cobra.Command) {
	cmd.Flags().BoolP("force", "f", false, "Force re-index")
	cmd.Flags().Bool("json", false, "Write the canonical scan result envelope as JSON")
	cmd.Flags().Bool(scan.WaitFlag, true, "Wait for indexing readiness after bootstrap completes")
	cmd.Flags().Bool("allow-partial", false, "Return success for partial or degraded readiness with warnings")
	cmd.Flags().Duration("timeout", 30*time.Minute, "Maximum time to spend proving readiness")
	cmd.Flags().Duration("poll-interval", 3*time.Second, "Readiness polling interval")
	cmd.Flags().String("discovery-report", "", "Write a discovery advisory JSON report to this path")
	cmd.Flags().String("workspace-root", "", "Explicit workspace root for source detection")
}

func scanOptionsFromCommand(cmd *cobra.Command, args []string) (scan.Options, error) {
	path := "."
	if len(args) > 0 {
		path = args[0]
	}
	explicitRoot, err := cmd.Flags().GetString("workspace-root")
	if err != nil {
		return scan.Options{}, err
	}
	target, err := scan.ResolveTarget(path, explicitRoot)
	if err != nil {
		return scan.Options{}, err
	}
	reposDir, err := scan.ReposDir(target.Root)
	if err != nil {
		return scan.Options{}, err
	}
	force, _ := cmd.Flags().GetBool("force")
	jsonOutput, _ := cmd.Flags().GetBool("json")
	wait, _ := cmd.Flags().GetBool(scan.WaitFlag)
	allowPartial, _ := cmd.Flags().GetBool("allow-partial")
	timeout, _ := cmd.Flags().GetDuration("timeout")
	pollInterval, _ := cmd.Flags().GetDuration("poll-interval")
	discoveryReport, _ := cmd.Flags().GetString("discovery-report")
	profile, _ := cmd.Flags().GetString("profile")
	if strings.TrimSpace(discoveryReport) != "" {
		discoveryReport, err = filepath.Abs(discoveryReport)
		if err != nil {
			return scan.Options{}, fmt.Errorf("resolve discovery report path %q: %w", discoveryReport, err)
		}
	}
	if timeout <= 0 {
		return scan.Options{}, fmt.Errorf("timeout must be greater than zero")
	}
	if pollInterval <= 0 {
		return scan.Options{}, fmt.Errorf("poll-interval must be greater than zero")
	}
	return scan.Options{
		Force:           force,
		JSON:            jsonOutput,
		Wait:            wait,
		AllowPartial:    allowPartial,
		Timeout:         timeout,
		PollInterval:    pollInterval,
		DiscoveryReport: discoveryReport,
		ReposDir:        reposDir,
		Profile:         profile,
		Target:          target,
	}, nil
}

// writeScanJSON writes an indented JSON envelope without HTML escaping.
func writeScanJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
