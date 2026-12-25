// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package exports

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRegistryAndSARIFStatusAndRemediationCoverage(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	var buf bytes.Buffer
	direct := true
	snap := Snapshot{
		Scope:       Scope{Kind: ScopeKindRepository, RepositoryID: "repo-1"},
		GeneratedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Status: SnapshotStatus{
			ReportSchemaVersion: "v1",
			ReadinessState:      "evidence_incomplete",
			ReadinessFreshness:  "stale",
			ExitCode:            4,
			ExitReason:          "missing_evidence",
			ScopeMode:           "scoped",
			MissingEvidence:     []string{"advisory_coverage"},
			IncompleteReasons:   []string{"advisory snapshot stale"},
			UnsupportedTargets: []UnsupportedTarget{{
				TargetKind: "lockfile",
				Ecosystem:  "unknown",
				Reason:     "unsupported",
				Count:      1,
			}},
		},
		Findings: []Finding{{
			FindingID:       "f1",
			CVEID:           "CVE-2026-0001",
			PackageID:       "npm:ws",
			PackageName:     "ws",
			ObservedVersion: "1.0.0",
			FixedVersion:    "1.0.1",
			ImpactStatus:    "affected_exact",
			Severity:        SeverityHigh,
			RepositoryID:    "repo-1",
			Remediation: &Remediation{
				CurrentVersion:      "1.0.0",
				VulnerableRange:     "<1.0.1",
				FixedVersionSource:  "osv",
				MatchReason:         "semver",
				FirstPatchedVersion: "1.0.1",
				ManifestRange:       "^1.0.0",
				ManifestAllowsFix:   "yes",
				Confidence:          "high",
				Reason:              "direct upgrade",
				Direct:              &direct,
				MissingEvidence:     []string{"none"},
			},
		}},
	}

	if err := reg.Export(&buf, FormatSARIF, snap, Options{}); err != nil {
		t.Fatalf("reg.Export(sarif): %v", err)
	}
	out := buf.String()
	for _, want := range []string{sarifRuleEvidenceIncomplete, "advisory_coverage", "advisory snapshot stale", "firstPatchedVersion"} {
		if !strings.Contains(out, want) {
			t.Errorf("SARIF output missing %q", want)
		}
	}

	// Unsupported status rule branch.
	var unsupBuf bytes.Buffer
	snap.Status.ReadinessState = "unsupported"
	if err := reg.Export(&unsupBuf, FormatSARIF, snap, Options{}); err != nil {
		t.Fatalf("reg.Export(unsupported): %v", err)
	}
	if !strings.Contains(unsupBuf.String(), sarifRuleUnsupported) {
		t.Fatal("missing unsupported rule in SARIF")
	}

	// Unknown format fails closed.
	if err := reg.Export(&bytes.Buffer{}, Format("unknown"), snap, Options{}); err == nil {
		t.Fatal("expected unknown format error")
	}
	// Invalid scope fails closed.
	if err := reg.Export(&bytes.Buffer{}, FormatSARIF, Snapshot{}, Options{}); err == nil {
		t.Fatal("expected invalid scope error")
	}

	// Empty remediation returns nil; zero time returns "".
	if buildSARIFRemediation(&Remediation{}) != nil {
		t.Fatal("expected nil for empty Remediation")
	}
	if buildSARIFRemediation(nil) != nil {
		t.Fatal("expected nil for nil Remediation")
	}
	if formatSARIFTime(time.Time{}) != "" {
		t.Fatal("expected empty string for zero time")
	}
	if sarifStatusMessage(SnapshotStatus{}) == "" {
		t.Fatal("expected non-empty fallback message")
	}
}
