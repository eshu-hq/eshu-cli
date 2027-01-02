// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/eshu-hq/eshu-cli/internal/cli/apierr"
	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
)

const remoteRulePackDiffPath = "/api/v0/rule-packs/diff"

// DiffPoster is the minimal HTTP client interface required for live shadow-plan
// diff requests.
type DiffPoster interface {
	PostEnvelope(path string, body, result any) error
}

// RemoteDiffOptions configures HTTP shadow-plan diffing against Eshu API.
type RemoteDiffOptions struct {
	PackPath     string
	BaselinePath string
}

// RemoteDiffRequest is the POST payload sent to /api/v0/rule-packs/diff.
type RemoteDiffRequest struct {
	PackYAML     string `json:"pack_yaml"`
	PackName     string `json:"pack_name,omitempty"`
	PackDigest   string `json:"pack_digest,omitempty"`
	BaselineYAML string `json:"baseline_yaml,omitempty"`
}

// RemoteDiffResult captures the decoded HTTP shadow-plan diff response.
type RemoteDiffResult struct {
	Mode       string         `json:"mode"`
	PackName   string         `json:"pack_name"`
	PackDigest string         `json:"pack_digest"`
	Response   map[string]any `json:"response"`
}

// DiffRemote validates the local pack file(s) and posts a shadow-plan diff
// request over HTTP to POST /api/v0/rule-packs/diff.
func DiffRemote(poster DiffPoster, opts RemoteDiffOptions) (RemoteDiffResult, error) {
	if poster == nil {
		return RemoteDiffResult{}, fmt.Errorf("remote API client is required")
	}
	candBytes, candPack, err := readAndDecodePackFile(opts.PackPath)
	if err != nil {
		return RemoteDiffResult{}, fmt.Errorf("candidate pack: %w", err)
	}
	digest, err := candPack.Digest()
	if err != nil {
		return RemoteDiffResult{}, fmt.Errorf("candidate pack digest: %w", err)
	}

	req := RemoteDiffRequest{
		PackYAML:   string(candBytes),
		PackName:   candPack.Metadata.Name,
		PackDigest: digest,
	}
	if basePath := strings.TrimSpace(opts.BaselinePath); basePath != "" {
		baseBytes, _, baseErr := readAndDecodePackFile(basePath)
		if baseErr != nil {
			return RemoteDiffResult{}, fmt.Errorf("baseline pack: %w", baseErr)
		}
		req.BaselineYAML = string(baseBytes)
	}

	var resp map[string]any
	if err := poster.PostEnvelope(remoteRulePackDiffPath, req, &resp); err != nil {
		return RemoteDiffResult{}, classifyRemoteDiffError(err)
	}
	if envErr := extractEnvelopeError(resp); envErr != nil {
		return RemoteDiffResult{}, envErr
	}
	if resp == nil {
		resp = map[string]any{}
	}
	return RemoteDiffResult{
		Mode:       "remote",
		PackName:   candPack.Metadata.Name,
		PackDigest: digest,
		Response:   resp,
	}, nil
}

func classifyRemoteDiffError(err error) error {
	status, ok := apierr.StatusCode(err)
	if !ok {
		return fmt.Errorf("remote rule-pack diff request failed: %w", err)
	}
	switch status {
	case http.StatusNotFound:
		return fmt.Errorf("remote rule-pack diff endpoint %s is not available on this server (HTTP 404); upgrade the server or run offline with --facts <file>: %w", remoteRulePackDiffPath, err)
	case http.StatusNotImplemented:
		return fmt.Errorf("remote rule-pack shadow-plan diff is not enabled on this server (HTTP 501); run offline with --facts <file>: %w", err)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("remote rule-pack diff authentication failed (HTTP %d); check --api-key or ESHU_API_KEY: %w", status, err)
	default:
		return fmt.Errorf("remote rule-pack diff failed (HTTP %d): %w", status, err)
	}
}

func extractEnvelopeError(resp map[string]any) error {
	rawErr, ok := resp["error"]
	if !ok || rawErr == nil {
		return nil
	}
	errObj, ok := rawErr.(map[string]any)
	if !ok {
		return fmt.Errorf("remote rule-pack diff returned error: %v", rawErr)
	}
	code, _ := errObj["code"].(string)
	msg, _ := errObj["message"].(string)
	if code != "" && msg != "" {
		return fmt.Errorf("remote rule-pack diff error (%s): %s", code, msg)
	}
	if msg != "" {
		return fmt.Errorf("remote rule-pack diff error: %s", msg)
	}
	if code != "" {
		return fmt.Errorf("remote rule-pack diff error: %s", code)
	}
	return fmt.Errorf("remote rule-pack diff returned an unspecified error")
}

// RenderDiff writes an offline DiffReport as JSON or human-readable text.
func RenderDiff(w io.Writer, jsonOutput bool, report DiffReport) error {
	if jsonOutput {
		return jsonwrite.Write(w, report)
	}
	if _, err := fmt.Fprintf(
		w,
		"Pack diff (%s): candidate=%s@%s facts=%d\n",
		report.Mode, report.Candidate.Name, report.Candidate.Version, report.Facts,
	); err != nil {
		return err
	}
	if report.Baseline != nil {
		if _, err := fmt.Fprintf(
			w,
			"Baseline: %s@%s digest=%s\n",
			report.Baseline.Name, report.Baseline.Version, report.Baseline.Digest,
		); err != nil {
			return err
		}
	}
	s := report.Summary
	if _, err := fmt.Fprintf(
		w,
		"Intents:   +%d -%d ~%d =%d\nDecisions: +%d -%d ~%d =%d\n",
		s.AddedIntents, s.RemovedIntents, s.ChangedIntents, s.UnchangedIntents,
		s.AddedDecisions, s.RemovedDecisions, s.ChangedDecisions, s.UnchangedDecisions,
	); err != nil {
		return err
	}
	for _, entry := range report.Intents.Added {
		if _, err := fmt.Fprintf(w, "  + intent %s\n", entry.Key); err != nil {
			return err
		}
	}
	for _, entry := range report.Intents.Removed {
		if _, err := fmt.Fprintf(w, "  - intent %s\n", entry.Key); err != nil {
			return err
		}
	}
	for _, change := range report.Intents.Changed {
		if _, err := fmt.Fprintf(w, "  ~ intent %s\n", change.Key); err != nil {
			return err
		}
	}
	return nil
}

// RenderRemoteDiff writes a RemoteDiffResult as JSON or human-readable text.
func RenderRemoteDiff(w io.Writer, jsonOutput bool, res RemoteDiffResult) error {
	if jsonOutput {
		return jsonwrite.Write(w, res)
	}
	if _, err := fmt.Fprintf(
		w,
		"Remote pack diff: pack=%s digest=%s\n",
		res.PackName, res.PackDigest,
	); err != nil {
		return err
	}
	return jsonwrite.Write(w, res.Response)
}
