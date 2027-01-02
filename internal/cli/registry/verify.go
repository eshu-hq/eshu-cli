// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	sdkregistry "github.com/eshu-hq/eshu-sdk/registry"
)

// VerifyIssue is one structured validation issue reported by `registry verify`
// and `component index verify`.
type VerifyIssue struct {
	Code        sdkregistry.IssueCode `json:"code"`
	Path        string                `json:"path"`
	ComponentID string                `json:"component_id,omitempty"`
	Message     string                `json:"message"`
}

// VerifyResult is the deterministic output of verifying one registry index.
type VerifyResult struct {
	Valid      bool          `json:"valid"`
	EntryCount int           `json:"entry_count"`
	Issues     []VerifyIssue `json:"issues,omitempty"`
}

// VerifyFile reads, decodes, and validates a local CommunityExtensionIndex
// YAML file. When validation reports issues, both the populated VerifyResult
// and a non-nil error are returned.
func VerifyFile(path string) (VerifyResult, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return VerifyResult{}, fmt.Errorf("registry index path is required")
	}
	raw, err := readBoundedFile(trimmed, sdkregistry.MaxIndexBytes)
	if err != nil {
		return VerifyResult{}, err
	}
	return VerifyBytes(raw)
}

// VerifyBytes decodes and validates raw CommunityExtensionIndex YAML bytes.
func VerifyBytes(raw []byte) (VerifyResult, error) {
	index, err := sdkregistry.DecodeIndex(raw)
	if err != nil {
		return VerifyResult{}, err
	}
	if _, err := loadReservedFactKinds(); err != nil {
		return VerifyResult{}, err
	}
	report := sdkregistry.ValidateWithOptions(index, sdkregistry.Options{
		ReservedFactKinds: isCoreFactKind,
	})
	issues := make([]VerifyIssue, 0, len(report.Issues))
	for _, issue := range report.Issues {
		issues = append(issues, VerifyIssue{
			Code:        issue.Code,
			Path:        issue.Field,
			ComponentID: issue.ComponentID,
			Message:     issue.Message,
		})
	}
	result := VerifyResult{
		Valid:      report.Valid,
		EntryCount: len(index.Entries),
		Issues:     issues,
	}
	if !result.Valid {
		return result, fmt.Errorf("registry index verification failed: %d issue(s)", len(result.Issues))
	}
	return result, nil
}

// RenderVerify writes a VerifyResult as JSON or human-readable text.
func RenderVerify(w io.Writer, jsonOutput bool, result VerifyResult) error {
	if jsonOutput {
		return jsonwrite.Write(w, result)
	}
	if result.Valid {
		_, err := fmt.Fprintf(w, "verified registry index (%d entries)\n", result.EntryCount)
		return err
	}
	if _, err := fmt.Fprintf(
		w,
		"registry index verification failed (%d entries, %d issues)\n",
		result.EntryCount, len(result.Issues),
	); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, issue := range result.Issues {
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", issue.Code, issue.Path, issue.ComponentID, issue.Message); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// RunVerify loads, verifies, and renders a local registry index file. Both
// `eshu registry verify` and `eshu component index verify` delegate here.
func RunVerify(w io.Writer, jsonOutput bool, path string) error {
	result, err := VerifyFile(path)
	if result.Valid || len(result.Issues) > 0 {
		if renderErr := RenderVerify(w, jsonOutput, result); renderErr != nil {
			return renderErr
		}
	}
	return err
}

func readBoundedFile(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- operator-supplied local index path
	if err != nil {
		return nil, fmt.Errorf("read registry index: %w", unwrapPathError(err))
	}
	defer func() {
		_ = f.Close()
	}()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read registry index: %w", unwrapPathError(err))
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("registry index exceeds maximum size of %d bytes", maxBytes)
	}
	return raw, nil
}

func unwrapPathError(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) && pe.Err != nil {
		return pe.Err
	}
	return err
}
