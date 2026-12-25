// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Verify inventories the documentation under opts.Path and checks each
// extracted claim against the loaded truth surface and workspace/API resolvers.
func Verify(ctx context.Context, opts VerifyOptions, deps Deps) (Result, error) {
	surface, err := LoadTruthSurface(opts.TruthFile)
	if err != nil {
		return Result{}, err
	}
	inventory, err := InventoryDocuments(opts)
	if err != nil {
		return Result{}, err
	}
	commands := MergeCommands(surface.CoreCommands, commandTruth(deps))
	verifier := NewVerifier(VerifierOptions{
		Commands:               commands,
		HTTPEndpoints:          surface.HTTPEndpoints,
		EnvironmentVariables:   EnvironmentTruth(opts.Path),
		LocalPathResolver:      NewLocalPathResolver(opts.Path),
		ContainerImageResolver: deps.ContainerImageResolver,
		TerraformResolver:      NewTerraformAddressResolver(opts.Path),
		MaxDocuments:           opts.Limit,
		MaxDocumentBytes:       opts.MaxDocumentBytes,
		ScopeID:                opts.Scope,
		Now:                    deps.Now,
	})
	result, err := verifier.Verify(ctx, inventory.Documents)
	if err != nil {
		return Result{}, err
	}
	result.Truncated = result.Truncated || inventory.Truncated
	return Result{Verification: result}, nil
}

func commandTruth(deps Deps) []CommandTruth {
	if deps.CommandTruth == nil {
		return nil
	}
	return deps.CommandTruth()
}

// NormalizeImageTruthMode trims and lowercases an image truth selector,
// defaulting an empty value to "auto".
func NormalizeImageTruthMode(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return "auto"
	}
	return value
}

// NewEnvelope wraps a verification result in the command's canonical JSON
// envelope. A non-nil err is recorded in the error block while the caller
// retains ownership of the process exit code.
func NewEnvelope(result VerificationResult, err error) Envelope {
	findings := result.Findings
	if findings == nil {
		findings = []VerificationFinding{}
	}
	packets := result.EvidencePackets
	if packets == nil {
		packets = []VerificationEvidencePacket{}
	}
	envelope := Envelope{
		Data: EnvelopeData{
			Findings:        findings,
			EvidencePackets: packets,
			Summary:         result.Summary,
			Truncated:       result.Truncated,
		},
		Truth: map[string]any{
			"capability": "documentation.verify",
			"basis":      "active documentation claim verification",
			"freshness":  map[string]any{"state": FreshnessFresh},
		},
	}
	if err != nil {
		envelope.Error = &EnvelopeError{
			Code:    "documentation_verification_failed",
			Message: err.Error(),
		}
	}
	return envelope
}

// RenderText writes the canonical summary line plus one line per non-valid
// finding. Valid findings are omitted so the default output stays scannable.
func RenderText(w io.Writer, result VerificationResult) error {
	summary := result.Summary
	if _, err := fmt.Fprintf(
		w,
		"Docs verify: documents=%d claims=%d valid=%d contradicted=%d missing_evidence=%d unsupported=%d truncated=%t\n",
		summary.DocumentsScanned,
		summary.ClaimsChecked,
		summary.Valid,
		summary.Contradicted,
		summary.MissingEvidence,
		summary.UnsupportedClaimType,
		result.Truncated,
	); err != nil {
		return err
	}
	for _, finding := range result.Findings {
		if finding.Status == VerificationStatusValid {
			continue
		}
		if _, err := fmt.Fprintf(w, "- %s %s %s\n", finding.Status, finding.ClaimType, finding.NormalizedClaim); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSON writes the envelope as indented JSON.
func WriteJSON(w io.Writer, envelope Envelope) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(envelope)
}
