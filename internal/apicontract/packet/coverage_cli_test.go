// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package packet

import (
	"strings"
	"testing"

	querycontract "github.com/eshu-hq/eshu-cli/internal/apicontract"
)

func TestNormalizeUnsupportedTargetsMergesAndSortsDeterministically(t *testing.T) {
	t.Parallel()

	if got := NormalizeUnsupportedTargets(nil); got != nil {
		t.Fatalf("NormalizeUnsupportedTargets(nil) = %#v", got)
	}
	if got := NormalizeUnsupportedTargets([]UnsupportedTarget{
		{TargetKind: "", Reason: "missing_kind"},
		{TargetKind: "unknown_kind", Reason: "bad_kind"},
		{TargetKind: UnsupportedTargetKindEcosystem, Reason: "   "},
	}); got != nil {
		t.Fatalf("NormalizeUnsupportedTargets(only invalid) = %#v", got)
	}

	got := NormalizeUnsupportedTargets([]UnsupportedTarget{
		{TargetKind: UnsupportedTargetKindPackageManagerFile, Reason: "unsupported_patch", Ecosystem: "npm", LockfileFlavor: "yarn", FeatureToken: "patch", Count: 0},
		{TargetKind: UnsupportedTargetKindPackageManagerFile, Reason: "unsupported_patch", Ecosystem: "npm", LockfileFlavor: "yarn", FeatureToken: "patch", Count: 2},
		{TargetKind: UnsupportedTargetKindEcosystem, Reason: "unsupported_ecosystem", Ecosystem: "ruby", Count: 1},
		{TargetKind: UnsupportedTargetKindEcosystem, Reason: "unsupported_ecosystem", Ecosystem: "go", Count: 1},
		{TargetKind: UnsupportedTargetKindPackageManagerFile, Reason: "unsupported_patch", Ecosystem: "npm", LockfileFlavor: "pnpm", FeatureToken: "catalog", Count: 1},
		{TargetKind: UnsupportedTargetKindPackageManagerFile, Reason: "unsupported_patch", Ecosystem: "npm", LockfileFlavor: "yarn", FeatureToken: "alias", Count: 1},
		{TargetKind: UnsupportedTargetKindEcosystem, Reason: "alpha_reason", Ecosystem: "go", Count: 1},
	})
	if len(got) != 6 {
		t.Fatalf("len(got) = %d, want 6: %#v", len(got), got)
	}
	if got[0].TargetKind != UnsupportedTargetKindEcosystem || got[0].Reason != "alpha_reason" {
		t.Fatalf("got[0] = %#v", got[0])
	}
	last := got[len(got)-1]
	if last.FeatureToken != "patch" || last.Count != 3 {
		t.Fatalf("merged yarn patch row = %#v, want count 3", last)
	}
}

func TestProvenanceIsEmptyAndExplanationFilterScope(t *testing.T) {
	t.Parallel()

	if !(Provenance{}).IsEmpty() {
		t.Fatal("zero Provenance must be empty")
	}
	if (Provenance{SelectedSeveritySource: "nvd"}).IsEmpty() {
		t.Fatal("non-zero Provenance must not be empty")
	}

	if (ExplanationFilter{}).HasBoundedScope() {
		t.Fatal("empty filter must not have bounded scope")
	}
	if !(ExplanationFilter{FindingID: "finding-1"}).HasBoundedScope() {
		t.Fatal("FindingID should bound scope")
	}
	if (ExplanationFilter{CVEID: "CVE-2026-0001"}).HasBoundedScope() {
		t.Fatal("CVEID alone must not bound scope")
	}
	if !(ExplanationFilter{CVEID: "CVE-2026-0001", PackageID: "pkg:npm/x"}).HasBoundedScope() {
		t.Fatal("CVEID + PackageID should bound scope")
	}
	if (ExplanationFilter{AdvisoryID: "GHSA-1"}).HasBoundedScope() {
		t.Fatal("AdvisoryID alone must not bound scope")
	}
	f := ExplanationFilter{
		CVEID:         "CVE-2026-0001",
		AdvisoryID:    "GHSA-1",
		PackageID:     "pkg:npm/x",
		RepositoryID:  "repo-1",
		SubjectDigest: "sha256:abc",
		ImageRef:      "img:v1",
		WorkloadID:    "wl-1",
		ServiceID:     "svc-1",
	}
	if !f.HasBoundedScope() {
		t.Fatal("full filter should have bounded scope")
	}
	scope := f.ReadinessScope()
	if scope.CVEID != f.CVEID || scope.ServiceID != f.ServiceID || scope.ImageRef != f.ImageRef {
		t.Fatalf("ReadinessScope() = %#v", scope)
	}
}

func TestRenderInvestigationPacketCoversAllMarkdownAndHTMLSections(t *testing.T) {
	t.Parallel()

	pkt := InvestigationEvidencePacket{
		PacketID: "pkt-123",
		Schema:   InvestigationEvidencePacketSchema,
		Refusal:  PacketRefusalNone,
		Identity: PacketIdentity{
			Family:   InvestigationFamilySupplyChainImpact,
			Basis:    "authoritative_graph",
			Subject:  map[string]string{"advisory_id": "GHSA-1", "repository_id": "repo-1"},
			Question: "What services are affected?",
		},
		Answer: PacketAnswer{
			TruthClass:         "deterministic",
			Supported:          true,
			Partial:            true,
			Summary:            "One workload affected.",
			UnsupportedReasons: []string{"sbom incomplete"},
		},
		Freshness: querycontract.TruthFreshness{State: querycontract.FreshnessFresh},
		SourceFacts: []PacketSourceFact{
			{FactID: "fact-1", EvidenceFamily: "advisory", Summary: "GHSA-1"},
		},
		ReducerDecisions: []PacketReducerDecision{
			{State: "affected", Subject: "pkg:npm/x", Reason: "matched range"},
		},
		GraphAnswers: []PacketGraphAnswer{
			{Hop: "service", Present: true, Relationship: "RUNS", From: "wl-1", To: "svc-1"},
			{Hop: "sbom", Present: false},
		},
		MissingEvidence: []PacketMissingHop{
			{Hop: "sbom", Reason: "not ingested"},
		},
		SemanticObservations: []PacketSemanticObservation{
			{Provider: "demo", Observation: "high risk"},
		},
		Reproduce: []PacketReproduceStep{
			{Description: "cli", Command: "eshu investigation export"},
		},
		Redaction:   PacketRedaction{Profile: "share_safe", Version: "1"},
		Validation:  PacketValidation{Status: "passed"},
		Bounds:      PacketBounds{Truncated: true, TruncatedLayers: []string{"source_facts"}},
		Limitations: []string{"bounded to 50 facts"},
	}

	md, err := RenderInvestigationPacket(pkt, InvestigationPacketFormatMarkdown)
	if err != nil {
		t.Fatalf("RenderInvestigationPacket(md) = %v", err)
	}
	for _, want := range []string{
		"## Semantic observations (1, optional)",
		"## Reproduce",
		"### Unsupported / partial reasons",
		"### Limitations",
		"RUNS wl-1→svc-1",
		"truncated layers: source_facts",
	} {
		if !strings.Contains(string(md), want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}

	htmlOut, err := RenderInvestigationPacket(pkt, InvestigationPacketFormatHTML)
	if err != nil {
		t.Fatalf("RenderInvestigationPacket(html) = %v", err)
	}
	if !strings.Contains(string(htmlOut), "<!DOCTYPE html>") {
		t.Fatalf("html output missing doctype:\n%s", htmlOut)
	}

	if _, err := RenderInvestigationPacket(pkt, InvestigationPacketFormat("xml")); err == nil {
		t.Fatal("RenderInvestigationPacket(xml) expected error")
	}
}
