// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/competitiveparity"
)

func newCompetitiveParityFixtureRepoRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	docs := map[string]string{
		"docs/public/reference/first-run-evidence.md":            "first-run-evidence redacted truth Next commands Recommended follow-ups Missing evidence complete partial stale failed first-run report --from --format json Outcome Runtime shape First query Diagnosis human-readable onboarding artifact support/debug packet",
		"docs/public/reference/operator-digest.md":               "operator_digest.v1 unsupported truth suggested_questions next_calls question_limit missing evidence truncation unsupported stale source_refs route names MCP tool what Eshu knows what it does not know asking next first-five-minutes onboarding incident handoff",
		"docs/public/reference/investigation-evidence-packet.md": "investigation_evidence_packet.v2 missing_evidence source-backed reproduce exact route/tool/command partial truncated unsupported_reasons packet_id source_fact_ids citation handles what was observed what the reducer decided graph answers instant local artifact portable",
		"docs/public/reference/capability-catalog.md":            "capability catalog general_availability implemented maturity known_gaps linked_issues proof_signals stale overlay entries generated to go run ./cmd/capability-inventory GET /api/v0/capabilities what gaps remain where it is exposed what proves it MCP tool Console prompt-ready",
	}
	for rel, body := range docs {
		target := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", target, err)
		}
		if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", target, err)
		}
	}
	fixtureSrc := filepath.Join("..", "..", "internal", "packetdogfood", "testdata", "fixture_benchmark.json")
	raw, err := os.ReadFile(fixtureSrc)
	if err != nil {
		t.Fatalf("read dogfood fixture %s: %v", fixtureSrc, err)
	}
	fixtureDst := filepath.Join(root, "internal", "packetdogfood", "testdata", "fixture_benchmark.json")
	if err := os.MkdirAll(filepath.Dir(fixtureDst), 0o750); err != nil {
		t.Fatalf("mkdir fixture dir: %v", err)
	}
	if err := os.WriteFile(fixtureDst, raw, 0o600); err != nil {
		t.Fatalf("write dogfood fixture: %v", err)
	}
	return root
}

func TestCompetitiveParityValidateJSONUsesLiveInventory(t *testing.T) {
	repoRoot := newCompetitiveParityFixtureRepoRoot(t)
	var out bytes.Buffer
	cmd := newCompetitiveParityValidateCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--repo-root", repoRoot, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("competitive parity validate error = %v", err)
	}
	var report competitiveparity.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode report JSON: %v\n%s", err, out.String())
	}
	if !report.Pass {
		t.Fatalf("report.Pass = false, want true: %#v", report.Surfaces)
	}
	if report.SchemaVersion != competitiveparity.SchemaVersion {
		t.Fatalf("report.SchemaVersion = %q", report.SchemaVersion)
	}
	if !reportHasPassedCheck(report, competitiveparity.CheckExercise, "operator_digest_artifact") {
		t.Fatalf("report missing passed operator digest exercise: %#v", report.Surfaces)
	}
}

func TestCompetitiveParityValidateMarkdownNamesPeerBaselines(t *testing.T) {
	repoRoot := newCompetitiveParityFixtureRepoRoot(t)
	var out bytes.Buffer
	cmd := newCompetitiveParityValidateCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--repo-root", repoRoot})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("competitive parity validate error = %v", err)
	}
	for _, want := range []string{
		"# Competitive Parity Gate",
		"graphify-style report readability",
		"CodeGraphContext-style portable artifact usability",
		"GitNexus-style agent workflow discoverability",
		"#3238",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("markdown output missing %q:\n%s", want, out.String())
		}
	}
}

func TestCompetitiveParityValidateReportsMissingDocs(t *testing.T) {
	repoRoot := t.TempDir()
	var out bytes.Buffer
	cmd := newCompetitiveParityValidateCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--repo-root", repoRoot, "--json"})
	err := cmd.Execute()
	var exitErr commandExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("competitive parity validate error = %T %v, want commandExitError", err, err)
	}
	if exitErr.ExitCode() != 1 {
		t.Fatalf("exitErr.ExitCode() = %d, want 1", exitErr.ExitCode())
	}
	var report competitiveparity.Report
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
		t.Fatalf("decode report JSON: %v\n%s", decodeErr, out.String())
	}
	if report.Pass {
		t.Fatal("report.Pass = true, want false")
	}
	if !reportHasFailedCheck(report, competitiveparity.CheckDoc, "docs/public/reference/capability-catalog.md") {
		t.Fatalf("report missing failed capability catalog doc check: %#v", report.Surfaces)
	}
	if strings.Contains(out.String(), repoRoot) {
		t.Fatalf("report leaked repo root %q:\n%s", repoRoot, out.String())
	}
	if !strings.Contains(out.String(), "dogfood fixture unavailable") {
		t.Fatalf("report missing redacted dogfood failure detail:\n%s", out.String())
	}
}

// The supported supply-chain packet fixture moved to
// internal/cli/compparity with the exercise logic; its regression test is
// TestSupportedSupplyChainPacketIsSupportedComplete in that package.

func TestRootCommandIncludesCompetitiveParityValidate(t *testing.T) {
	if !commandPathExists("competitive-parity validate") {
		t.Fatal("root command missing competitive-parity validate")
	}
}

func commandPathExists(want string) bool {
	for _, path := range commandPaths(rootCmd) {
		if path == want {
			return true
		}
	}
	return false
}

func reportHasFailedCheck(report competitiveparity.Report, kind competitiveparity.CheckKind, target string) bool {
	for _, surface := range report.Surfaces {
		for _, check := range surface.Checks {
			if check.Kind == kind && check.Target == target && check.Status == competitiveparity.CheckFail {
				return true
			}
		}
	}
	return false
}

func reportHasPassedCheck(report competitiveparity.Report, kind competitiveparity.CheckKind, target string) bool {
	for _, surface := range report.Surfaces {
		for _, check := range surface.Checks {
			if check.Kind == kind && check.Target == target && check.Status == competitiveparity.CheckPass {
				return true
			}
		}
	}
	return false
}
