// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package vulnscan

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/vulnerabilityparity"
	"github.com/eshu-hq/eshu-cli/internal/vulnerabilityparityproof"
)

type fakeEnvelopeFetcher struct {
	payload string
	err     error
}

func (f fakeEnvelopeFetcher) GetEnvelope(_ string, result any) error {
	if f.err != nil {
		return f.err
	}
	return json.Unmarshal([]byte(f.payload), result)
}

func TestParityHelpersAndEshuSource(t *testing.T) {
	t.Parallel()

	if got := NormalizeProviderName(" GitHub-Dependabot "); got != "github_dependabot" {
		t.Fatalf("NormalizeProviderName = %q", got)
	}
	if got := CleanStringSlice([]string{" NPM ", "", "PyPI", "  "}); len(got) != 2 || got[0] != "npm" || got[1] != "pypi" {
		t.Fatalf("CleanStringSlice = %v", got)
	}

	if _, err := ParitySource(ParityOptions{Provider: "github-dependabot"}); err == nil {
		t.Fatal("expected missing token error")
	}
	src, err := ParitySource(ParityOptions{Provider: "github-dependabot", ProviderToken: "tok", ProviderAPIURL: "https://api.example"})
	if err != nil || src == nil {
		t.Fatalf("ParitySource github = (%v, %v)", src, err)
	}
	if _, err := ParitySource(ParityOptions{Provider: "unknown"}); err == nil {
		t.Fatal("expected unsupported provider error")
	}
	if got := ParityEvidenceSource(ParityOptions{ProviderAlertsFile: "/tmp/a.json"}); got != "operator_local_summary" {
		t.Fatalf("ParityEvidenceSource file = %q", got)
	}
	if got := ParityEvidenceSource(ParityOptions{Provider: "github-dependabot"}); got != "github_dependabot_api" {
		t.Fatalf("ParityEvidenceSource api = %q", got)
	}

	data := ParityData(vulnerabilityparityproof.AggregateReport{RepositoriesChecked: 1}, ParityOptions{Provider: "github-dependabot"})
	if data["command"] != "vuln-scan provider-parity" {
		t.Fatalf("ParityData command = %v", data["command"])
	}

	if _, err := (EshuSource{}).ListEshuFindings(context.Background(), vulnerabilityparityproof.RepositoryTarget{EshuRepositoryID: "r1"}, 10); err == nil {
		t.Fatal("expected nil client error")
	}
	if _, err := (EshuSource{Client: fakeEnvelopeFetcher{err: errors.New("net")}}).ListEshuFindings(context.Background(), vulnerabilityparityproof.RepositoryTarget{EshuRepositoryID: "r1"}, 10); err == nil {
		t.Fatal("expected fetch error")
	}
	if _, err := (EshuSource{Client: fakeEnvelopeFetcher{payload: `{"error":{"message":"bad"}}`}}).ListEshuFindings(context.Background(), vulnerabilityparityproof.RepositoryTarget{EshuRepositoryID: "r1"}, 10); err == nil {
		t.Fatal("expected envelope error")
	}
	page, err := (EshuSource{Client: fakeEnvelopeFetcher{
		payload: `{"data":{"findings":[{"finding_id":"f1","advisory_id":"GHSA-1","cve_id":"CVE-2026-1","ecosystem":"npm","package_name":"pkg","package_id":"npm:pkg","observed_version":"1.0.0","fixed_version":"1.0.1","impact_status":"affected_exact","reachability":{"state":"reachable"}}],"count":1,"limit":10,"truncated":false,"readiness":{"readiness_state":"ready_with_findings","freshness":"fresh","evidence_sources":[{"family":"package.consumption","fact_count":2,"freshness":"fresh"},{"family":"vulnerability.advisory","fact_count":3,"freshness":"fresh"},{"family":"sbom","fact_count":1,"freshness":"fresh"}]}},"truth":{"level":"exact","freshness":{"state":"fresh"}}}`,
	}}).ListEshuFindings(context.Background(), vulnerabilityparityproof.RepositoryTarget{EshuRepositoryID: "r1"}, 10)
	if err != nil {
		t.Fatalf("ListEshuFindings: %v", err)
	}
	if len(page.Findings) != 1 || page.Findings[0].Status != vulnerabilityparity.StatusOpen {
		t.Fatalf("unexpected page: %+v", page)
	}
	if !page.Evidence.HasDependency || !page.Evidence.HasAdvisory {
		t.Fatalf("expected dependency & advisory evidence true, got %+v", page.Evidence)
	}

	if ev := ParityEvidenceFromReadiness(nil); ev.HasDependency || ev.HasAdvisory {
		t.Fatalf("nil readiness should yield empty evidence: %+v", ev)
	}
	if st := parityFreshnessState(map[string]any{"freshness": "stale"}, nil); st != "stale" {
		t.Fatalf("parityFreshnessState = %q", st)
	}
	if st := parityFreshnessState(nil, map[string]any{"freshness": map[string]any{"state": "fresh"}}); st != "fresh" {
		t.Fatalf("parityFreshnessState truth = %q", st)
	}
}

func TestVEXSARIFScopeAndValueHelpers(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	filePath := filepath.Join(dir, "package.json")
	if err := os.WriteFile(filePath, []byte(`{"name":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bytesCount, filesCount := measureRepositoryFootprint(dir)
	if bytesCount == 0 || filesCount != 1 {
		t.Fatalf("measureRepositoryFootprint(dir) = (%d, %d), want (>0, 1)", bytesCount, filesCount)
	}
	singleBytes, singleFiles := measureRepositoryFootprint(filePath)
	if singleBytes == 0 || singleFiles != 1 {
		t.Fatalf("measureRepositoryFootprint(file) = (%d, %d)", singleBytes, singleFiles)
	}
	if b, f := measureRepositoryFootprint(""); b != 0 || f != 0 {
		t.Fatalf("measureRepositoryFootprint('') = (%d, %d)", b, f)
	}

	if got := firstPositiveInt(0, -1, 7, 9); got != 7 {
		t.Fatalf("firstPositiveInt = %d", got)
	}
	if got := firstPositiveInt(0, -2); got != 0 {
		t.Fatalf("firstPositiveInt zero = %d", got)
	}
	if got := floatFromAny(int(3)); got != 3 {
		t.Fatalf("floatFromAny(int) = %v", got)
	}
	if got := floatFromAny(int64(4)); got != 4 {
		t.Fatalf("floatFromAny(int64) = %v", got)
	}
	if got := floatFromAny(float32(2.5)); got != 2.5 {
		t.Fatalf("floatFromAny(float32) = %v", got)
	}
	if got := floatFromAny("nope"); got != 0 {
		t.Fatalf("floatFromAny(string) = %v", got)
	}
	if got := cloneAndSortStrings([]string{"b", "a"}); len(got) != 2 || got[0] != "a" {
		t.Fatalf("cloneAndSortStrings = %v", got)
	}
	if got := mergeStringLists([]string{"b", "a"}, []string{"c", "a"}); len(got) != 3 {
		t.Fatalf("mergeStringLists = %v", got)
	}
	if got := intFromAny(json.Number("12")); got != 12 {
		t.Fatalf("intFromAny(json.Number) = %d", got)
	}
	if got := intFromAny(int64(9)); got != 9 {
		t.Fatalf("intFromAny(int64) = %d", got)
	}
	if got := intPtrFromAny(float64(8)); got == nil || *got != 8 {
		t.Fatalf("intPtrFromAny = %v", got)
	}
	if got := intPtrFromAny("bad"); got != nil {
		t.Fatalf("intPtrFromAny(bad) = %v", got)
	}

	if got := severityFromCVSS(9.8); got != "critical" {
		t.Fatalf("severityFromCVSS(9.8) = %q", got)
	}
	if got := severityFromCVSS(7.5); got != "high" {
		t.Fatalf("severityFromCVSS(7.5) = %q", got)
	}
	if got := severityFromCVSS(5.0); got != "medium" {
		t.Fatalf("severityFromCVSS(5.0) = %q", got)
	}
	if got := severityFromCVSS(2.0); got != "low" {
		t.Fatalf("severityFromCVSS(2.0) = %q", got)
	}
	if got := severityFromCVSS(0); got != "unknown" {
		t.Fatalf("severityFromCVSS(0) = %q", got)
	}

	if got := sarifHelpURI(map[string]any{"help_uri": "https://osv.dev/v/1"}, nil); got != "https://osv.dev/v/1" {
		t.Fatalf("sarifHelpURI direct = %q", got)
	}
	if got := sarifHelpURI(nil, map[string]any{"advisory_sources": []any{map[string]any{"url": "https://nvd.nist.gov/vuln/1"}}}); !strings.Contains(got, "nvd.nist.gov") {
		t.Fatalf("sarifHelpURI provenance = %q", got)
	}
	if got := sarifHelpURI(nil, nil); got != "" {
		t.Fatalf("sarifHelpURI empty = %q", got)
	}

	if got := ReadinessState(map[string]any{"readiness_state": "unsupported"}, 0); got != "unsupported" {
		t.Fatalf("ReadinessState = %q", got)
	}
	if got := ReadinessState(nil, 2); got != "ready_with_findings" {
		t.Fatalf("ReadinessState count>0 = %q", got)
	}
	if got := ReadinessState(nil, 0); got != "ready_zero_findings" {
		t.Fatalf("ReadinessState nil/0 = %q", got)
	}

	reportFindings := []ReportFinding{
		{
			FindingID:  "f-2",
			AdvisoryID: "GHSA-2222",
			CVEID:      "CVE-2026-0002",
			Target:     ReportFindingTarget{RepositoryID: "repo-1"},
			Package:    ReportPackageContext{PackageID: "npm:ws", PackageName: "ws", Ecosystem: "npm"},
			Affected:   ReportAffectedContext{Status: "affected_exact", Confidence: "high"},
			EvidenceHandles: []EvidenceHandle{
				{Kind: "fact", ID: "b"},
				{Kind: "", ID: ""},
				{Kind: "fact", ID: "a"},
			},
		},
		{
			AdvisoryID: "GHSA-1111",
			Affected:   ReportAffectedContext{Status: "not_affected_known_fixed"},
		},
		{
			Package:  ReportPackageContext{PackageID: "pkg-only"},
			Affected: ReportAffectedContext{Status: "possibly_affected"},
		},
		{
			Affected: ReportAffectedContext{Status: "unrecognized"},
		},
	}
	stmts := vexStatements(reportFindings)
	if len(stmts) != 3 {
		t.Fatalf("vexStatements len = %d, want 3 (%+v)", len(stmts), stmts)
	}
	if id := vexStatementID(ReportFinding{}); id != "eshu-vex-unknown" {
		t.Fatalf("vexStatementID empty = %q", id)
	}
	if st, _ := vexStatus("affected_exact"); st != "affected" {
		t.Fatalf("vexStatus affected = %q", st)
	}
	if st, _ := vexStatus("not_affected_known_fixed"); st != "not_affected" {
		t.Fatalf("vexStatus fixed = %q", st)
	}
	if st, _ := vexStatus("unknown_impact"); st != "under_investigation" {
		t.Fatalf("vexStatus unknown = %q", st)
	}
	if st, _ := vexStatus("other"); st != "" {
		t.Fatalf("vexStatus other = %q", st)
	}
	if got := sarifUnsupportedTargets([]map[string]any{
		{},
		{"target_kind": "lockfile", "ecosystem": "unknown", "reason": "unsupported", "count": 1},
	}); len(got) != 1 {
		t.Fatalf("sarifUnsupportedTargets = %+v", got)
	}
	if got := sarifLocations(map[string]any{
		"manifest_path":   "package.json",
		"start_line":      10,
		"source_location": map[string]any{"path": "package-lock.json", "line": 4},
		"locations":       []any{map[string]any{"uri": "package.json", "start_line": 10}},
	}); len(got) != 2 {
		t.Fatalf("sarifLocations = %+v, want 2 deduplicated", got)
	}

	snaps := readinessSourceSnapshots(map[string]any{
		"source_snapshots": []any{
			map[string]any{"source": "osv", "ecosystem": "npm", "freshness": "stale", "complete": false},
		},
	})
	if len(snaps) != 1 || snaps[0].Source != "osv" {
		t.Fatalf("readinessSourceSnapshots = %+v", snaps)
	}
	missing := PackageRegistryMissingEvidence(&ScopePlan{
		ObservedDependencyFacts:  2,
		PackageRegistryFacts:     0,
		PackageRegistryFreshness: "missing",
	}, "ready_zero_findings")
	if len(missing) == 0 {
		t.Fatal("expected missing package registry evidence")
	}
	if got := PackageRegistryMissingEvidence(nil, "ready_zero_findings"); got != nil {
		t.Fatalf("nil plan = %v, want nil", got)
	}
	if got := PackageRegistryMissingEvidence(&ScopePlan{ObservedDependencyFacts: 0}, "ready_zero_findings"); got != nil {
		t.Fatalf("zero deps = %v, want nil", got)
	}

	// RenderSummary across findings, warnings, incomplete, and unsupported states.
	var sumBuf strings.Builder
	res := Result{
		RepositoryID:   "repo-1",
		ReadinessState: "evidence_incomplete",
		ScopeMode:      ScopeModeScoped,
		Count:          1,
		Truncated:      true,
		Warnings:       []string{"partial warning"},
		Findings: []map[string]any{{
			"finding_id":       "f1",
			"cve_id":           "CVE-2026-0001",
			"package_name":     "ws",
			"observed_version": "1.0.0",
			"fixed_version":    "1.0.1",
			"impact_status":    "affected_exact",
			"severity":         "high",
			"cvss_score":       7.5,
			"reachability": map[string]any{
				"state":             "reachable",
				"confidence":        "high",
				"source":            "callgraph",
				"evidence":          "main->ws",
				"reason":            "direct call",
				"language_maturity": "ga",
				"missing_evidence":  []any{"dynamic_trace"},
			},
			"priority": map[string]any{
				"bucket":       "p0",
				"score":        95,
				"reason":       "exploited",
				"reason_codes": []any{"kev"},
			},
			"remediation": map[string]any{
				"current_version":       "1.0.0",
				"first_patched_version": "1.0.1",
				"direct":                true,
			},
		}},
		Readiness: map[string]any{
			"readiness_state":    "evidence_incomplete",
			"freshness":          "stale",
			"missing_evidence":   []any{"advisory_coverage"},
			"incomplete_reasons": []any{"stale advisory"},
			"evidence_sources": []any{
				map[string]any{"family": "package.consumption", "fact_count": 2, "freshness": "fresh"},
				map[string]any{"family": "vulnerability.advisory", "fact_count": 0, "freshness": "stale"},
				map[string]any{"family": "package.registry", "fact_count": 0, "freshness": "stale"},
			},
		},
	}
	if err := RenderSummary(&sumBuf, res); err != nil {
		t.Fatalf("RenderSummary: %v", err)
	}
	if !strings.Contains(sumBuf.String(), "CVE-2026-0001") {
		t.Fatalf("RenderSummary missing CVE: %s", sumBuf.String())
	}

	// BuildVEXDocument and WriteSARIF with full finding + reachability.
	report := BuildReport(res, Now())
	vexDoc, err := BuildVEXDocument(res, report)
	if err != nil || len(vexDoc.Statements) != 1 {
		t.Fatalf("BuildVEXDocument = (%d stmts, %v)", len(vexDoc.Statements), err)
	}
	var sarifBuf strings.Builder
	if err := WriteSARIF(&sarifBuf, res, report); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	if !strings.Contains(sarifBuf.String(), "CVE-2026-0001") {
		t.Fatalf("WriteSARIF missing CVE")
	}

	// ApplyScope + ExitClassification across states.
	for _, state := range []string{
		"ready_zero_findings",
		"ready_with_findings",
		"unsupported",
		"evidence_incomplete",
		"target_incomplete",
		"not_configured",
		"readiness_unavailable",
	} {
		count := 0
		if state == "ready_with_findings" {
			count = 1
		}
		code, reason := ExitClassification(state, count)
		if reason == "" || (state != "ready_zero_findings" && code == 0) {
			t.Errorf("ExitClassification(%q) = (%d, %q)", state, code, reason)
		}
	}
	scoped := Result{
		ScopeMode:      ScopeModeScoped,
		ReadinessState: "ready_zero_findings",
		Readiness: map[string]any{
			"readiness_state": "ready_zero_findings",
			"evidence_sources": []any{
				map[string]any{"family": "package.consumption", "fact_count": 2, "freshness": "fresh"},
				map[string]any{"family": "package.registry", "fact_count": 0, "freshness": "stale"},
				map[string]any{"family": "vulnerability.advisory", "fact_count": 0, "freshness": "stale"},
			},
		},
	}
	if f := ApplyScope(&scoped); f == nil || f.Code != 4 {
		t.Fatalf("ApplyScope fail-closed = %+v", f)
	}
	broad := Result{
		ScopeMode:      ScopeModeBroad,
		ReadinessState: "ready_zero_findings",
		Readiness: map[string]any{
			"readiness_state": "ready_zero_findings",
			"evidence_sources": []any{
				map[string]any{"family": "package.consumption", "fact_count": 2, "freshness": "fresh"},
				map[string]any{"family": "package.registry", "fact_count": 1, "freshness": "fresh"},
				map[string]any{"family": "vulnerability.advisory", "fact_count": 1, "freshness": "stale"},
			},
		},
	}
	_ = ApplyScope(&broad)

	// Cover additional RenderSummary, ParityEvidenceFromReadiness, and helper branches.
	for _, tc := range []Result{
		{RepositoryID: "repo-1", ReadinessState: "ready_zero_findings", ScopeMode: ScopeModeScoped},
		{RepositoryID: "repo-1", ReadinessState: "unsupported", ScopeMode: ScopeModeScoped, Readiness: map[string]any{
			"unsupported_targets": []any{map[string]any{"ecosystem": "erlang", "reason": "unsupported"}},
		}},
		{RepositoryID: "repo-1", ReadinessState: "target_incomplete", Warnings: []string{"w1"}},
	} {
		var b strings.Builder
		if err := RenderSummary(&b, tc); err != nil {
			t.Fatalf("RenderSummary(%s): %v", tc.ReadinessState, err)
		}
	}
	ev := ParityEvidenceFromReadiness(map[string]any{
		"evidence_sources": []any{
			map[string]any{"family": "package.consumption", "fact_count": float64(2), "freshness": "fresh"},
			map[string]any{"family": "vulnerability.advisory", "fact_count": 3, "freshness": "fresh"},
			map[string]any{"family": "sbom.component", "fact_count": float64(1), "freshness": "fresh"},
			map[string]any{"family": "container_image.identity", "fact_count": float64(1), "freshness": "fresh"},
		},
	})
	if !ev.HasDependency || !ev.HasAdvisory || !ev.HasSBOM || !ev.HasImage {
		t.Fatalf("ParityEvidenceFromReadiness = %+v", ev)
	}
	evMissing := ParityEvidenceFromReadiness(map[string]any{
		"evidence_sources": []any{
			map[string]any{"family": "package.consumption", "fact_count": float64(2)},
			map[string]any{"family": "vulnerability.advisory", "fact_count": float64(2)},
			map[string]any{"family": "sbom.attestation", "fact_count": float64(1)},
			map[string]any{"family": "container_image.identity", "fact_count": float64(1)},
		},
		"missing_evidence": []any{"owned_packages", "advisory_sources", "sbom_or_image_evidence"},
	})
	if evMissing.HasDependency || evMissing.HasAdvisory || evMissing.HasSBOM || evMissing.HasImage {
		t.Fatalf("missing_evidence must clear flags, got %+v", evMissing)
	}
	if intPtrFromAny(int(1)) == nil || intPtrFromAny(int64(2)) == nil || intPtrFromAny(json.Number("3")) == nil {
		t.Fatal("intPtrFromAny numeric conversions failed")
	}
	if got := highestPriority([]map[string]any{
		{"priority_bucket": "low"},
		{"priority_bucket": "high"},
		{"priority_bucket": "medium"},
	}); got != "high" {
		t.Fatalf("highestPriority = %q", got)
	}
	if ResolveScopeMode(true) != ScopeModeBroad || ResolveScopeMode(false) != ScopeModeScoped {
		t.Fatal("ResolveScopeMode mismatch")
	}
}
