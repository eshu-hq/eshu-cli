// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// VerifierOptions configures documentation verification truth sources and bounds.
type VerifierOptions struct {
	Commands               []CommandTruth
	HTTPEndpoints          []HTTPEndpointTruth
	EnvironmentVariables   []string
	LocalPathResolver      LocalPathResolver
	ContainerImageResolver ContainerImageResolver
	TerraformResolver      TerraformAddressResolver
	MaxDocuments           int
	MaxDocumentBytes       int
	ScopeID                string
	GenerationID           string
	SourceSystem           string
	Now                    func() time.Time
}

// Verifier actively checks documentation claims against supplied truth sources.
type Verifier struct {
	commands          map[string]struct{}
	argCommands       map[string]struct{}
	endpoints         map[string]struct{}
	endpointTemplates []endpointTemplate
	envVars           map[string]struct{}
	localPaths        LocalPathResolver
	containerImages   ContainerImageResolver
	terraform         TerraformAddressResolver
	maxDocuments      int
	maxBytes          int
	scopeID           string
	generationID      string
	sourceSystem      string
	now               func() time.Time
}

type endpointTemplate struct {
	method string
	regex  *regexp.Regexp
}

// NewVerifier constructs a bounded documentation verifier.
func NewVerifier(options VerifierOptions) *Verifier {
	now := options.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	v := &Verifier{
		commands:        map[string]struct{}{},
		argCommands:     map[string]struct{}{},
		endpoints:       map[string]struct{}{},
		envVars:         map[string]struct{}{},
		localPaths:      options.LocalPathResolver,
		containerImages: options.ContainerImageResolver,
		terraform:       options.TerraformResolver,
		maxDocuments:    options.MaxDocuments,
		maxBytes:        options.MaxDocumentBytes,
		scopeID:         firstNonEmpty(options.ScopeID, "documentation-verify-local"),
		generationID:    firstNonEmpty(options.GenerationID, defaultGenerationID(now())),
		sourceSystem:    firstNonEmpty(options.SourceSystem, "local_docs"),
		now:             now,
	}
	if v.maxDocuments <= 0 {
		v.maxDocuments = defaultMaxDocuments
	}
	if v.maxBytes <= 0 {
		v.maxBytes = defaultMaxDocumentBytes
	}
	for _, command := range options.Commands {
		key := commandKey(command.Path)
		if key != "" {
			v.commands[key] = struct{}{}
			if command.AllowsArgs {
				v.argCommands[key] = struct{}{}
			}
		}
	}
	for _, endpoint := range options.HTTPEndpoints {
		key := endpointKey(endpoint.Method, endpoint.Path)
		if key != "" {
			v.endpoints[key] = struct{}{}
		}
		if template := newEndpointTemplate(endpoint.Method, endpoint.Path); template.regex != nil {
			v.endpointTemplates = append(v.endpointTemplates, template)
		}
	}
	for _, envVar := range options.EnvironmentVariables {
		envVar = strings.TrimSpace(envVar)
		if envVar != "" {
			v.envVars[envVar] = struct{}{}
		}
	}
	return v
}

// Verify extracts supported claims and evaluates them against truth sources.
func (v *Verifier) Verify(ctx context.Context, documents []DocumentInput) (VerificationResult, error) {
	result := VerificationResult{
		Findings:        []VerificationFinding{},
		EvidencePackets: []VerificationEvidencePacket{},
	}
	limit := v.maxDocuments
	if len(documents) < limit {
		limit = len(documents)
	}
	if len(documents) > limit {
		result.Truncated = true
	}
	for i := 0; i < limit; i++ {
		select {
		case <-ctx.Done():
			return VerificationResult{}, ctx.Err()
		default:
		}
		doc := documents[i]
		content := doc.Content
		if len(content) > v.maxBytes {
			content = content[:v.maxBytes]
			result.Truncated = true
		}
		if doc.ContentTruncated {
			result.Truncated = true
		}
		result.Summary.DocumentsScanned++
		result.Summary.BytesScanned += len(content)
		for _, claim := range extractClaims(content) {
			finding, packet := v.verifyClaim(doc, claim)
			result.Findings = append(result.Findings, finding)
			result.EvidencePackets = append(result.EvidencePackets, packet)
			result.Summary.add(finding.Status)
		}
	}
	result.Summary.EvidencePackets = len(result.EvidencePackets)
	result.Summary.DocumentationFindings = len(result.Findings)
	return result, nil
}

func (v *Verifier) verifyClaim(doc DocumentInput, claim extractedClaim) (VerificationFinding, VerificationEvidencePacket) {
	status := VerificationStatusUnsupportedClaimType
	truthLevel := TruthLevelDerived
	switch claim.claimType {
	case ClaimTypeCLICommand:
		if v.commandMatches(claim.normalized) {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusContradicted
		}
	case ClaimTypeHTTPEndpoint:
		if _, ok := v.endpoints[claim.normalized]; ok || v.endpointTemplateMatches(claim.normalized) {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusContradicted
		}
	case ClaimTypeEnvironmentVariable:
		if _, ok := v.envVars[claim.normalized]; ok {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusMissingEvidence
		}
	case ClaimTypeLocalPath:
		if v.localPaths == nil {
			status = VerificationStatusUnsupportedClaimType
			break
		}
		resolution := v.localPaths(doc, claim.normalized)
		if !resolution.Supported {
			status = VerificationStatusMissingEvidence
		} else if resolution.Exists {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusContradicted
		}
	case ClaimTypeContainerImageRef:
		if v.containerImages == nil {
			status = VerificationStatusUnsupportedClaimType
			break
		}
		resolution := v.containerImages(doc, claim.normalized)
		if !resolution.Supported {
			status = VerificationStatusMissingEvidence
		} else if resolution.Exists {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusContradicted
		}
	case ClaimTypeTerraformAddress:
		if v.terraform == nil {
			status = VerificationStatusUnsupportedClaimType
			break
		}
		resolution := v.terraform(doc, claim.normalized)
		if !resolution.Supported {
			status = VerificationStatusMissingEvidence
		} else if resolution.Exists {
			status = VerificationStatusValid
			truthLevel = TruthLevelExact
		} else {
			status = VerificationStatusContradicted
		}
	}

	version := v.version()
	canonicalURI := canonicalDocumentURI(v.sourceSystem, doc)
	sourceID := "doc-source:" + stableID("documentation-source", map[string]any{
		"source_system": v.sourceSystem,
		"canonical_uri": canonicalURI,
	})
	documentID := "doc:" + stableID("documentation-document", map[string]any{
		"source_id":     sourceID,
		"canonical_uri": canonicalURI,
		"path":          doc.Path,
	})
	sectionID := "line:" + stableID("documentation-line", map[string]any{
		"document_id": documentID,
		"line":        claim.line,
	})
	claimID := "claim:" + stableID("documentation-claim", map[string]any{
		"document_id": documentID,
		"line":        claim.line,
		"type":        claim.claimType,
		"claim":       claim.normalized,
	})
	findingID := "finding:" + stableID(documentationClaimVerificationFindingType, map[string]any{
		"document_id": documentID,
		"claim_id":    claimID,
		"claim":       claim.normalized,
	})
	packetID := "doc-packet:" + stableID(documentationClaimVerificationFindingType, map[string]any{
		"finding_id": findingID,
		"version":    version,
	})
	finding := VerificationFinding{
		FindingID:        findingID,
		FindingVersion:   version,
		FindingType:      documentationClaimVerificationFindingType,
		Status:           status,
		TruthLevel:       truthLevel,
		FreshnessState:   FreshnessFresh,
		SourceID:         sourceID,
		DocumentID:       documentID,
		SectionID:        sectionID,
		ClaimID:          claimID,
		ClaimType:        claim.claimType,
		ClaimText:        claim.text,
		NormalizedClaim:  claim.normalized,
		Summary:          claim.claimType + " claim " + status + ": " + claim.normalized,
		EvidencePacketID: packetID,
		ClaimByteOffset:  claim.byteOffset,
		ClaimByteLength:  claim.byteLength,
	}
	packet := VerificationEvidencePacket{
		PacketID:      packetID,
		PacketVersion: version,
		FindingID:     findingID,
		Payload:       v.evidencePacketPayload(doc, claim, finding, packetID, canonicalURI),
	}
	return finding, packet
}

func (v *Verifier) commandMatches(normalized string) bool {
	if _, ok := v.commands[normalized]; ok {
		return true
	}
	for command := range v.argCommands {
		if strings.HasPrefix(normalized, command+" ") {
			return true
		}
	}
	return false
}

func (v *Verifier) evidencePacketPayload(
	doc DocumentInput,
	claim extractedClaim,
	finding VerificationFinding,
	packetID string,
	canonicalURI string,
) map[string]any {
	version := finding.FindingVersion
	excerptHash := stableID("documentation-excerpt", map[string]any{"claim": claim.text})
	citation := map[string]any{
		"entity_id":    finding.DocumentID,
		"content_hash": excerptHash,
	}
	if finding.ClaimByteLength > 0 {
		citation["byte_offset"] = finding.ClaimByteOffset
		citation["byte_length"] = finding.ClaimByteLength
	}
	return map[string]any{
		"packet_id":      packetID,
		"packet_version": version,
		"generated_at":   version,
		"finding_id":     finding.FindingID,
		"finding":        findingPayload(finding),
		"unified_evidence": map[string]any{
			"kind":       finding.FindingType,
			"confidence": truthLevelConfidence(finding.TruthLevel),
			"citation":   citation,
			"provenance": map[string]any{
				"basis":     "derived",
				"rationale": finding.Summary,
				"source":    "documentation_verifier",
			},
		},
		"document": map[string]any{
			"source_id":     finding.SourceID,
			"document_id":   finding.DocumentID,
			"canonical_uri": canonicalURI,
			"revision_id":   doc.RevisionID,
			"title":         doc.Path,
			"truncated":     doc.ContentTruncated,
		},
		"section": map[string]any{
			"section_id":       finding.SectionID,
			"source_start_ref": finding.SectionID,
			"source_end_ref":   finding.SectionID,
		},
		"bounded_excerpt": map[string]any{
			"text":             claim.text,
			"text_hash":        excerptHash,
			"source_start_ref": finding.SectionID,
			"source_end_ref":   finding.SectionID,
		},
		"linked_entities": []any{},
		"current_truth": map[string]any{
			"claim_key":        claim.claimType,
			"documented_value": claim.normalized,
			"truth_level":      finding.TruthLevel,
			"freshness_state":  finding.FreshnessState,
		},
		"evidence_refs": []any{map[string]any{
			"source_system":    v.sourceSystem,
			"source_uri":       canonicalURI,
			"source_record_id": doc.Path,
		}},
		"truth": map[string]any{
			"label":     finding.TruthLevel,
			"basis":     "documentation verifier truth source comparison",
			"ambiguity": []any{},
		},
		"permissions": visibilityPayload(),
		"states": map[string]any{
			"finding_state":       finding.Status,
			"freshness_state":     finding.FreshnessState,
			"permission_decision": "allowed",
		},
	}
}

func findingPayload(finding VerificationFinding) map[string]any {
	return map[string]any{
		"finding_id":          finding.FindingID,
		"finding_version":     finding.FindingVersion,
		"finding_type":        finding.FindingType,
		"status":              finding.Status,
		"truth_level":         finding.TruthLevel,
		"freshness_state":     finding.FreshnessState,
		"source_id":           finding.SourceID,
		"document_id":         finding.DocumentID,
		"section_id":          finding.SectionID,
		"claim_id":            finding.ClaimID,
		"claim_type":          finding.ClaimType,
		"claim_text":          finding.ClaimText,
		"normalized_claim":    finding.NormalizedClaim,
		"summary":             finding.Summary,
		"evidence_packet_id":  finding.EvidencePacketID,
		"evidence_packet_url": "/api/v0/documentation/findings/" + finding.FindingID + "/evidence-packet",
		"claim_byte_offset":   finding.ClaimByteOffset,
		"claim_byte_length":   finding.ClaimByteLength,
		"permissions":         visibilityPayload(),
		"states": map[string]any{
			"finding_state":       finding.Status,
			"freshness_state":     finding.FreshnessState,
			"permission_decision": "allowed",
		},
	}
}

func visibilityPayload() map[string]any {
	return map[string]any{
		"viewer_can_read_source":    true,
		"source_acl_evaluated":      true,
		"packet_redacted":           false,
		"write_permission_decision": "external_updater_must_check",
	}
}

func truthLevelConfidence(level string) float64 {
	switch level {
	case TruthLevelExact:
		return 1
	case TruthLevelDerived:
		return 0.5
	default:
		return 0.25
	}
}

func (s *VerificationSummary) add(status string) {
	s.ClaimsChecked++
	switch status {
	case VerificationStatusValid:
		s.Valid++
	case VerificationStatusContradicted:
		s.Contradicted++
	case VerificationStatusMissingEvidence:
		s.MissingEvidence++
	case VerificationStatusUnsupportedClaimType:
		s.UnsupportedClaimType++
	}
}

func (v *Verifier) version() string {
	return v.now().UTC().Format(time.RFC3339Nano) + "#" + v.generationID
}

func defaultGenerationID(now time.Time) string {
	var randomBytes [12]byte
	if _, err := rand.Read(randomBytes[:]); err == nil {
		return "documentation-verify:" + now.UTC().Format(time.RFC3339Nano) + ":" + hex.EncodeToString(randomBytes[:])
	}
	return "documentation-verify:" + now.UTC().Format(time.RFC3339Nano)
}

func canonicalDocumentURI(sourceSystem string, doc DocumentInput) string {
	if uri := strings.TrimSpace(doc.SourceURI); uri != "" {
		return uri
	}
	return strings.TrimSpace(sourceSystem) + ":" + strings.TrimSpace(doc.Path)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func stableID(namespace string, payload map[string]any) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte(namespace))
	_, _ = hash.Write([]byte{0})
	raw, err := json.Marshal(payload)
	if err == nil {
		_, _ = hash.Write(raw)
	}
	return hex.EncodeToString(hash.Sum(nil))[:32]
}
