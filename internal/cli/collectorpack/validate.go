// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package collectorpack

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	sdkpack "github.com/eshu-hq/eshu-sdk/collectorpack"
)

// ValidateOptions configures offline collector-pack validation.
type ValidateOptions struct {
	Path string
}

// PackValidationResult records the validation outcome for one pack file.
type PackValidationResult struct {
	Path          string `json:"path"`
	Valid         bool   `json:"valid"`
	Name          string `json:"name,omitempty"`
	Version       string `json:"version,omitempty"`
	SourceSystem  string `json:"source_system,omitempty"`
	CollectorKind string `json:"collector_kind,omitempty"`
	Digest        string `json:"digest,omitempty"`
	EndpointCount int    `json:"endpoint_count,omitempty"`
	MappingCount  int    `json:"mapping_count,omitempty"`
	Error         string `json:"error,omitempty"`
}

// ValidateReport aggregates pack validation results.
type ValidateReport struct {
	Valid  bool                   `json:"valid"`
	Packs  []PackValidationResult `json:"packs"`
	Errors []string               `json:"errors,omitempty"`
}

// Validate validates one collector-pack file or directory of pack files offline.
func Validate(opts ValidateOptions) (ValidateReport, error) {
	target := strings.TrimSpace(opts.Path)
	if target == "" {
		return ValidateReport{}, fmt.Errorf("collector-pack path is required")
	}

	packFiles, err := collectPackFiles(target)
	if err != nil {
		return ValidateReport{}, err
	}

	report := ValidateReport{
		Valid: true,
		Packs: make([]PackValidationResult, 0, len(packFiles)),
	}
	for _, file := range packFiles {
		res := validateOnePack(file)
		report.Packs = append(report.Packs, res)
		if !res.Valid {
			report.Valid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s", file, res.Error))
		}
	}
	if !report.Valid {
		return report, fmt.Errorf("collector-pack validation failed (%d error(s))", len(report.Errors))
	}
	return report, nil
}

func collectPackFiles(target string) ([]string, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("stat collector-pack path %s: %w", target, err)
	}
	if !info.IsDir() {
		return []string{target}, nil
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf("read collector-pack directory %s: %w", target, err)
	}
	files := make([]string, 0, len(entries))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return nil, fmt.Errorf("resolve collector-pack path %s: %w", target, err)
	}
	skipCassettes := strings.EqualFold(filepath.Base(absTarget), "cassettes")
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}
		if skipCassettes || !isPackCandidateFile(name) {
			continue
		}
		files = append(files, filepath.Join(target, name))
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no collector pack files found in %s", target)
	}
	return files, nil
}

func isPackCandidateFile(name string) bool {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	if ext != ".yaml" && ext != ".yml" && ext != ".json" {
		return false
	}
	if strings.HasSuffix(lower, ".fixtures.yaml") || strings.HasSuffix(lower, ".fixtures.yml") || strings.HasSuffix(lower, ".fixtures.json") {
		return false
	}
	if strings.HasSuffix(lower, ".cassette.yaml") || strings.HasSuffix(lower, ".cassette.yml") || strings.HasSuffix(lower, ".cassette.json") {
		return false
	}
	switch lower {
	case "manifest.yaml", "manifest.yml", "corpus.yaml", "corpus.yml", "corpus.json", "fixtures.yaml", "fixtures.yml", "fixtures.json", "cases.yaml", "cases.yml":
		return false
	}
	return true
}

func validateOnePack(path string) PackValidationResult {
	res := PackValidationResult{Path: path}
	raw, err := os.ReadFile(path) // #nosec G304 -- operator-supplied local pack path
	if err != nil {
		res.Error = fmt.Sprintf("read pack: %v", err)
		return res
	}
	p, err := sdkpack.Decode(raw)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	digest, err := p.Digest()
	if err != nil {
		res.Error = fmt.Sprintf("compute digest: %v", err)
		return res
	}
	res.Valid = true
	res.Name = p.Metadata.Name
	res.Version = p.Metadata.Version
	res.SourceSystem = p.Metadata.SourceSystem
	res.CollectorKind = p.Metadata.CollectorKind
	res.Digest = digest
	res.EndpointCount = len(p.Endpoints)
	res.MappingCount = len(p.Mappings)
	return res
}

// RenderValidate writes a ValidateReport as JSON or human-readable text.
func RenderValidate(w io.Writer, jsonOutput bool, report ValidateReport) error {
	if jsonOutput {
		return jsonwrite.Write(w, report)
	}
	for _, p := range report.Packs {
		if p.Valid {
			if _, err := fmt.Fprintf(
				w,
				"VALID %s name=%s version=%s source=%s kind=%s endpoints=%d mappings=%d digest=%s\n",
				p.Path, p.Name, p.Version, p.SourceSystem, p.CollectorKind, p.EndpointCount, p.MappingCount, p.Digest,
			); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(w, "INVALID %s error=%s\n", p.Path, p.Error); err != nil {
			return err
		}
	}
	return nil
}
