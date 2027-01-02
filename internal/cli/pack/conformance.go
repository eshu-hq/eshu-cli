// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	"github.com/eshu-hq/eshu-sdk/rulepack/conformance"
)

// TestOptions configures offline six-cell conformance testing.
type TestOptions struct {
	PackPath     string
	FixturesPath string
	Shard        string
}

// CellsOutput is the JSON shape for `eshu pack test --list-cells --json`.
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

// RunTest runs the offline six-cell correlation-DSL conformance suite for one
// pack and its fixtures.
func RunTest(ctx context.Context, opts TestOptions) (conformance.Report, error) {
	packPath := strings.TrimSpace(opts.PackPath)
	if packPath == "" {
		return conformance.Report{}, fmt.Errorf("pack path is required (or pass --list-cells)")
	}
	shard, err := conformance.ParseShard(opts.Shard)
	if err != nil {
		return conformance.Report{}, err
	}
	fixturesPath := resolveFixturesPath(packPath, strings.TrimSpace(opts.FixturesPath))
	return conformance.Run(ctx, conformance.Options{
		PackPath:     packPath,
		FixturesPath: fixturesPath,
		Shard:        shard,
	})
}

// resolveFixturesPath keeps conformance.Run's standard directory lookup
// (corpus.yaml, fixtures.yaml, cases.yaml) and falls back to a matching
// <pack>.fixtures.yaml or sole *.fixtures.yaml inside a fixtures directory.
func resolveFixturesPath(packPath, fixturesPath string) string {
	if fixturesPath == "" {
		return ""
	}
	st, err := os.Stat(fixturesPath)
	if err != nil || !st.IsDir() {
		return fixturesPath
	}
	for _, name := range []string{"corpus.yaml", "fixtures.yaml", "cases.yaml"} {
		if _, statErr := os.Stat(filepath.Join(fixturesPath, name)); statErr == nil {
			return fixturesPath
		}
	}
	base := filepath.Base(packPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	for _, candidate := range []string{
		filepath.Join(fixturesPath, base+".fixtures.yaml"),
		filepath.Join(fixturesPath, stem+".fixtures.yaml"),
	} {
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate
		}
	}
	entries, err := os.ReadDir(fixturesPath)
	if err != nil {
		return fixturesPath
	}
	var yamlFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".fixtures.yaml") || strings.HasSuffix(lower, ".fixtures.yml") {
			yamlFiles = append(yamlFiles, filepath.Join(fixturesPath, entry.Name()))
		}
	}
	sort.Strings(yamlFiles)
	if len(yamlFiles) == 1 {
		return yamlFiles[0]
	}
	return fixturesPath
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
