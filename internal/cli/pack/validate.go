// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	"github.com/eshu-hq/eshu-sdk/rulepack"
	"github.com/eshu-hq/eshu-sdk/rulepack/manifest"
)

// ValidateOptions configures offline correlation-pack validation.
type ValidateOptions struct {
	Path         string
	ManifestPath string
}

// PackValidationResult records the validation outcome for one pack file.
type PackValidationResult struct {
	Path        string `json:"path"`
	Valid       bool   `json:"valid"`
	Name        string `json:"name,omitempty"`
	Version     string `json:"version,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Digest      string `json:"digest,omitempty"`
	RuleCount   int    `json:"rule_count,omitempty"`
	InputCount  int    `json:"input_count,omitempty"`
	OutputCount int    `json:"output_count,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ManifestValidationResult records the validation outcome for an optional
// correlation-pack manifest file.
type ManifestValidationResult struct {
	Path      string `json:"path"`
	Valid     bool   `json:"valid"`
	PackCount int    `json:"pack_count,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ValidateReport aggregates pack and optional manifest validation results.
type ValidateReport struct {
	Valid    bool                      `json:"valid"`
	Packs    []PackValidationResult    `json:"packs"`
	Manifest *ManifestValidationResult `json:"manifest,omitempty"`
	Errors   []string                  `json:"errors,omitempty"`
}

// Validate validates one pack file or directory of pack files offline and,
// when ManifestPath is set, decodes the manifest and checks entry consistency.
func Validate(opts ValidateOptions) (ValidateReport, error) {
	target := strings.TrimSpace(opts.Path)
	if target == "" {
		return ValidateReport{}, fmt.Errorf("pack path is required")
	}

	packFiles, isDir, err := collectPackFiles(target)
	if err != nil {
		return ValidateReport{}, err
	}

	report := ValidateReport{
		Valid: true,
		Packs: make([]PackValidationResult, 0, len(packFiles)),
	}
	byAbsPath := make(map[string]PackValidationResult, len(packFiles))

	for _, file := range packFiles {
		res := validateOnePack(file)
		report.Packs = append(report.Packs, res)
		if abs, absErr := filepath.Abs(file); absErr == nil {
			byAbsPath[filepath.Clean(abs)] = res
		}
		if !res.Valid {
			report.Valid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s", file, res.Error))
		}
	}

	if manifestPath := strings.TrimSpace(opts.ManifestPath); manifestPath != "" {
		mRes, mErrs := validateManifestConsistency(manifestPath, byAbsPath, !isDir)
		report.Manifest = &mRes
		if !mRes.Valid {
			report.Valid = false
			report.Errors = append(report.Errors, mErrs...)
		}
	}

	if !report.Valid {
		return report, fmt.Errorf("pack validation failed (%d error(s))", len(report.Errors))
	}
	return report, nil
}

func collectPackFiles(target string) ([]string, bool, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, false, fmt.Errorf("stat pack path %s: %w", target, err)
	}
	if !info.IsDir() {
		return []string{target}, false, nil
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, true, fmt.Errorf("read pack directory %s: %w", target, err)
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isPackCandidateFile(name) {
			continue
		}
		files = append(files, filepath.Join(target, name))
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, true, fmt.Errorf("no correlation pack files found in %s", target)
	}
	return files, true, nil
}

func isPackCandidateFile(name string) bool {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	if ext != ".yaml" && ext != ".yml" && ext != ".json" {
		return false
	}
	if strings.HasSuffix(lower, ".fixtures.yaml") || strings.HasSuffix(lower, ".fixtures.yml") {
		return false
	}
	switch lower {
	case "manifest.yaml", "manifest.yml", "corpus.yaml", "corpus.yml", "fixtures.yaml", "fixtures.yml", "cases.yaml", "cases.yml":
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
	p, err := rulepack.Decode(raw)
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
	res.Domain = p.Metadata.Domain
	res.Digest = digest
	res.RuleCount = len(p.Rules)
	res.InputCount = len(p.Inputs)
	res.OutputCount = len(p.Outputs)
	return res
}

func validateManifestConsistency(
	manifestPath string,
	packsByAbs map[string]PackValidationResult,
	singlePack bool,
) (ManifestValidationResult, []string) {
	res := ManifestValidationResult{Path: manifestPath}
	raw, err := os.ReadFile(manifestPath) // #nosec G304 -- operator-supplied local manifest path
	if err != nil {
		res.Error = fmt.Sprintf("read manifest: %v", err)
		return res, []string{fmt.Sprintf("%s: %s", manifestPath, res.Error)}
	}
	m, err := manifest.DecodeManifest(raw)
	if err != nil {
		res.Error = err.Error()
		return res, []string{fmt.Sprintf("%s: %s", manifestPath, res.Error)}
	}
	if err := m.Validate(); err != nil {
		res.Error = err.Error()
		return res, []string{fmt.Sprintf("%s: %s", manifestPath, res.Error)}
	}

	absManifest, err := filepath.Abs(manifestPath)
	if err != nil {
		res.Error = fmt.Sprintf("resolve manifest path: %v", err)
		return res, []string{fmt.Sprintf("%s: %s", manifestPath, res.Error)}
	}
	manifestDir := filepath.Dir(absManifest)
	res.PackCount = len(m.Packs)

	var errs []string
	matchedSingle := false
	for i, entry := range m.Packs {
		entryPath := filepath.Clean(filepath.Join(manifestDir, filepath.FromSlash(entry.File)))
		packRes, ok := packsByAbs[entryPath]
		if !ok {
			if singlePack {
				continue
			}
			errs = append(errs, fmt.Sprintf("manifest packs[%d] (%s): referenced pack not found in validated target", i, entry.File))
			continue
		}
		matchedSingle = true
		if !packRes.Valid {
			continue
		}
		if entry.Digest != "" && entry.Digest != packRes.Digest {
			errs = append(errs, fmt.Sprintf("manifest packs[%d] (%s): digest %s does not match pack digest %s", i, entry.File, entry.Digest, packRes.Digest))
		}
		if entry.Domain != "" && entry.Domain != packRes.Domain {
			errs = append(errs, fmt.Sprintf("manifest packs[%d] (%s): domain %q does not match pack domain %q", i, entry.File, entry.Domain, packRes.Domain))
		}
	}

	if singlePack && !matchedSingle {
		errs = append(errs, fmt.Sprintf("manifest %s does not reference validated pack", manifestPath))
	}

	if len(errs) > 0 {
		res.Error = strings.Join(errs, "; ")
		return res, errs
	}
	res.Valid = true
	return res, nil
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
				"VALID %s name=%s version=%s domain=%s rules=%d digest=%s\n",
				p.Path, p.Name, p.Version, p.Domain, p.RuleCount, p.Digest,
			); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(w, "INVALID %s error=%s\n", p.Path, p.Error); err != nil {
			return err
		}
	}
	if report.Manifest != nil {
		m := report.Manifest
		if m.Valid {
			if _, err := fmt.Fprintf(w, "VALID manifest %s packs=%d\n", m.Path, m.PackCount); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(w, "INVALID manifest %s error=%s\n", m.Path, m.Error); err != nil {
				return err
			}
		}
	}
	return nil
}
