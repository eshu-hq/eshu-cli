// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import "time"

const (
	// ClaimTypeCLICommand identifies documentation claims about Eshu CLI commands.
	ClaimTypeCLICommand = "cli_command"
	// ClaimTypeHTTPEndpoint identifies documentation claims about HTTP API endpoints.
	ClaimTypeHTTPEndpoint = "http_endpoint"
	// ClaimTypeEnvironmentVariable identifies documentation claims about Eshu env vars.
	ClaimTypeEnvironmentVariable = "environment_variable"
	// ClaimTypeLocalPath identifies documentation claims about local repo paths.
	ClaimTypeLocalPath = "local_path"
	// ClaimTypeContainerImageRef identifies documentation claims about explicit container image refs.
	ClaimTypeContainerImageRef = "container_image_ref"
	// ClaimTypeTerraformAddress identifies documentation claims about explicit Terraform block addresses.
	ClaimTypeTerraformAddress = "terraform_address"
	// ClaimTypeShellCommand identifies a shell command outside this verifier slice.
	ClaimTypeShellCommand = "shell_command"

	// VerificationStatusValid means the claim matched a concrete truth source.
	VerificationStatusValid = "valid"
	// VerificationStatusContradicted means the claim conflicts with a truth source.
	VerificationStatusContradicted = "contradicted"
	// VerificationStatusMissingEvidence means the verifier had no matching truth source.
	VerificationStatusMissingEvidence = "missing_evidence"
	// VerificationStatusUnsupportedClaimType means extraction found a claim family that is not checked yet.
	VerificationStatusUnsupportedClaimType = "unsupported_claim_type"

	// TruthLevelExact means authoritative truth directly confirmed the claim.
	TruthLevelExact = "exact"
	// TruthLevelDerived means verification produced a bounded non-exact result.
	TruthLevelDerived = "derived"

	// FreshnessFresh reports that verification ran directly against current inputs.
	FreshnessFresh = "fresh"

	documentationClaimVerificationFindingType = "documentation_claim_verification"
	defaultMaxDocuments                       = 50
	defaultMaxDocumentBytes                   = 256 * 1024
)

// DocumentInput is one bounded documentation document revision to verify.
type DocumentInput struct {
	Path             string
	SourceURI        string
	RevisionID       string
	Content          string
	ContentTruncated bool
	ObservedAt       time.Time
}

// LocalPathResolver checks one normalized local path claim against caller-owned truth.
type LocalPathResolver func(DocumentInput, string) LocalPathResolution

// LocalPathResolution is the caller-supplied truth result for a local path claim.
type LocalPathResolution struct {
	Supported bool
	Exists    bool
}

// ContainerImageResolver checks one normalized container image claim against caller-owned truth.
type ContainerImageResolver func(DocumentInput, string) ContainerImageResolution

// ContainerImageResolution is the caller-supplied truth result for a container image claim.
type ContainerImageResolution struct {
	Supported bool
	Exists    bool
}

// TerraformAddressResolver checks one normalized Terraform address claim against caller-owned truth.
type TerraformAddressResolver func(DocumentInput, string) TerraformAddressResolution

// TerraformAddressResolution is the caller-supplied truth result for a Terraform address claim.
type TerraformAddressResolution struct {
	Supported bool
	Exists    bool
}

// VerifyOptions is the resolved input for one `eshu docs verify` run.
type VerifyOptions struct {
	Path             string
	Limit            int
	MaxDocumentBytes int
	ImageTruth       string
	TruthFile        string
	Scope            string
}

// Deps supplies caller-owned seams so this package stays free of process wiring.
type Deps struct {
	CommandTruth           func() []CommandTruth
	Now                    func() time.Time
	ContainerImageResolver ContainerImageResolver
}

// Result holds the verification outcome for one run.
type Result struct {
	Verification VerificationResult
}

// Envelope is the canonical JSON shape `eshu docs verify --json` writes.
type Envelope struct {
	Data  EnvelopeData   `json:"data"`
	Truth map[string]any `json:"truth"`
	Error *EnvelopeError `json:"error"`
}

// EnvelopeData is the payload half of Envelope.
type EnvelopeData struct {
	Findings        []VerificationFinding        `json:"findings"`
	EvidencePackets []VerificationEvidencePacket `json:"evidence_packets"`
	Summary         VerificationSummary          `json:"summary"`
	Truncated       bool                         `json:"truncated"`
}

// EnvelopeError reports why the command is exiting non-zero.
type EnvelopeError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// VerificationSummary reports bounded verification counters.
type VerificationSummary struct {
	DocumentsScanned      int `json:"documents_scanned"`
	BytesScanned          int `json:"bytes_scanned"`
	ClaimsChecked         int `json:"claims_checked"`
	Valid                 int `json:"valid"`
	Contradicted          int `json:"contradicted"`
	MissingEvidence       int `json:"missing_evidence"`
	UnsupportedClaimType  int `json:"unsupported_claim_type"`
	EvidencePackets       int `json:"evidence_packets"`
	DocumentationFindings int `json:"documentation_findings"`
}

// VerificationFinding is one documentation claim verification finding.
type VerificationFinding struct {
	FindingID        string `json:"finding_id"`
	FindingVersion   string `json:"finding_version"`
	FindingType      string `json:"finding_type"`
	Status           string `json:"status"`
	TruthLevel       string `json:"truth_level"`
	FreshnessState   string `json:"freshness_state"`
	SourceID         string `json:"source_id"`
	DocumentID       string `json:"document_id"`
	SectionID        string `json:"section_id"`
	ClaimID          string `json:"claim_id"`
	ClaimType        string `json:"claim_type"`
	ClaimText        string `json:"claim_text"`
	NormalizedClaim  string `json:"normalized_claim"`
	Summary          string `json:"summary"`
	EvidencePacketID string `json:"evidence_packet_id"`
	ClaimByteOffset  int    `json:"claim_byte_offset,omitempty"`
	ClaimByteLength  int    `json:"claim_byte_length,omitempty"`
}

// VerificationEvidencePacket is an immutable packet supporting one finding.
type VerificationEvidencePacket struct {
	PacketID      string         `json:"packet_id"`
	PacketVersion string         `json:"packet_version"`
	FindingID     string         `json:"finding_id"`
	Payload       map[string]any `json:"payload"`
}

// VerificationResult contains generated findings, packets, and summary counters.
type VerificationResult struct {
	Findings        []VerificationFinding        `json:"findings"`
	EvidencePackets []VerificationEvidencePacket `json:"evidence_packets"`
	Summary         VerificationSummary          `json:"summary"`
	Truncated       bool                         `json:"truncated"`
}
