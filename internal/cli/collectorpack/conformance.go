// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package collectorpack

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	"github.com/eshu-hq/eshu-sdk/collectorpack/conformance"
)

// TestOptions configures offline six-cell collector-pack conformance testing.
type TestOptions struct {
	Path         string
	FixturesPath string
	Shard        string
}

// CellsOutput is the JSON shape for `eshu collector-pack test --list-cells --json`.
type CellsOutput struct {
	Suite string   `json:"suite"`
	Shard string   `json:"shard,omitempty"`
	Cells []string `json:"cells"`
}

// ListCells writes the ordered conformance cell names (all six cells or a
// selected shard) as JSON or newline-delimited text.
func ListCells(w io.Writer, jsonOutput bool, shardRaw string) error {
	shard, err := conformance.ParseShard(shardRaw)
	if err != nil {
		return err
	}
	cells := conformance.Cells(shard)
	if jsonOutput {
		out := CellsOutput{
			Suite: conformance.SuiteName,
			Cells: cells,
		}
		if shard.IsSet() {
			out.Shard = fmt.Sprintf("%d/%d", shard.Index, shard.Total)
		}
		return jsonwrite.Write(w, out)
	}
	for _, cell := range cells {
		if _, err := fmt.Fprintln(w, cell); err != nil {
			return err
		}
	}
	return nil
}

// RunTest runs the offline six-cell collector-pack conformance suite for one
// pack file or a corpus directory.
func RunTest(ctx context.Context, opts TestOptions) (conformance.Report, error) {
	path := strings.TrimSpace(opts.Path)
	if path == "" {
		return conformance.Report{}, fmt.Errorf("collector-pack path is required (or pass --list-cells)")
	}
	shard, err := conformance.ParseShard(opts.Shard)
	if err != nil {
		return conformance.Report{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return conformance.Report{}, fmt.Errorf("stat collector-pack path %s: %w", path, err)
	}

	runOpts := conformance.Options{Shard: shard}
	fixturesPath := strings.TrimSpace(opts.FixturesPath)
	if info.IsDir() {
		if fixturesPath != "" {
			return conformance.Report{}, fmt.Errorf("--fixtures cannot be used with a corpus directory")
		}
		runOpts.CorpusDir = path
	} else {
		runOpts.PackPath = path
		runOpts.FixturesPath = fixturesPath
	}
	return conformance.Run(ctx, runOpts)
}

// RenderTestReport writes a conformance.Report as JSON or human-readable text.
func RenderTestReport(w io.Writer, jsonOutput bool, report conformance.Report) error {
	if jsonOutput {
		return jsonwrite.Write(w, report)
	}
	passed, failed, skipped := report.Counts()
	if _, err := fmt.Fprintf(
		w,
		"Suite: %s status=%s passed=%d failed=%d skipped=%d duration=%dms\n",
		report.Suite, report.Status, passed, failed, skipped, report.DurationMs,
	); err != nil {
		return err
	}
	for _, check := range report.Checks {
		status := strings.ToUpper(string(check.Status))
		line := fmt.Sprintf("  [%s] %s (%dms)", status, check.Name, check.DurationMs)
		if check.Detail != "" {
			line += " " + check.Detail
		}
		if check.Error != "" {
			line += " error=" + check.Error
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
