// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package collectorpack

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/collectorpack/conformance"
)

func TestListCellsTextJSONAndShard(t *testing.T) {
	t.Parallel()

	var textBuf bytes.Buffer
	if err := ListCells(&textBuf, false, ""); err != nil {
		t.Fatalf("ListCells(text): %v", err)
	}
	lines := strings.Split(strings.TrimSpace(textBuf.String()), "\n")
	want := []string{
		conformance.CellSchemaValidation,
		conformance.CellPositiveEmission,
		conformance.CellNegativeSuppression,
		conformance.CellRedactionAndSecretSafety,
		conformance.CellDeterminism,
		conformance.CellPaginationAndBounds,
	}
	if len(lines) != 6 {
		t.Fatalf("ListCells lines = %v", lines)
	}
	for i, cell := range want {
		if lines[i] != cell {
			t.Fatalf("ListCells[%d] = %q, want %q", i, lines[i], cell)
		}
	}

	for _, shard := range []string{"1/3", "2/3", "3/3"} {
		var jsonBuf bytes.Buffer
		if err := ListCells(&jsonBuf, true, shard); err != nil {
			t.Fatalf("ListCells(json %s): %v", shard, err)
		}
		var out CellsOutput
		if err := json.Unmarshal(jsonBuf.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal cells: %v", err)
		}
		if out.Suite != conformance.SuiteName || out.Shard != shard || len(out.Cells) == 0 {
			t.Fatalf("unexpected sharded cells output for %s: %+v", shard, out)
		}
	}

	if err := ListCells(&textBuf, false, "bad"); err == nil {
		t.Fatal("expected error for bad shard")
	}
}

func TestListCellsJSONGolden(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := ListCells(&buf, true, ""); err != nil {
		t.Fatal(err)
	}
	assertGoldenJSON(t, testdataPath("golden", "list-cells.json"), buf.Bytes())
}

func TestRunTestSinglePackFixturesAndCorpus(t *testing.T) {
	t.Parallel()

	packPath := testdataPath("packs", "pagerduty.yaml")
	fixturesPath := testdataPath("packs", "pagerduty.fixtures.yaml")

	report, err := RunTest(context.Background(), TestOptions{Path: packPath})
	if err != nil {
		t.Fatalf("auto-discovered fixtures RunTest() error = %v, report = %+v", err, report)
	}
	if !report.Passed() || len(report.Checks) != 6 {
		t.Fatalf("RunTest() report = %+v", report)
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderTestReport(&textBuf, false, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textBuf.String(), "passed=6 failed=0") || !strings.Contains(textBuf.String(), "[PASSED] pagination-and-bounds") {
		t.Fatalf("text output = %q", textBuf.String())
	}
	if err := RenderTestReport(&jsonBuf, true, report); err != nil {
		t.Fatal(err)
	}
	var decoded conformance.Report
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Passed() || len(decoded.Checks) != 6 {
		t.Fatalf("decoded report = %+v", decoded)
	}

	explicit, err := RunTest(context.Background(), TestOptions{
		Path:         packPath,
		FixturesPath: fixturesPath,
	})
	if err != nil || !explicit.Passed() {
		t.Fatalf("explicit fixtures file RunTest = (%+v, %v)", explicit, err)
	}

	dirReport, err := RunTest(context.Background(), TestOptions{
		Path:         testdataPath("packs", "loki.yaml"),
		FixturesPath: testdataPath("packs", "loki.fixtures"),
	})
	if err != nil || !dirReport.Passed() {
		t.Fatalf("explicit fixtures dir RunTest = (%+v, %v)", dirReport, err)
	}

	corpusReport, err := RunTest(context.Background(), TestOptions{Path: testdataPath()})
	if err != nil || !corpusReport.Passed() {
		t.Fatalf("corpus dir RunTest = (%+v, %v)", corpusReport, err)
	}

	shardReport, err := RunTest(context.Background(), TestOptions{
		Path:  packPath,
		Shard: "2/3",
	})
	if err != nil || len(shardReport.Checks) != 2 {
		t.Fatalf("sharded RunTest = (%+v, %v)", shardReport, err)
	}
}

func TestRunTestJSONGolden(t *testing.T) {
	t.Parallel()

	report, err := RunTest(context.Background(), TestOptions{
		Path: testdataPath("packs", "pagerduty.yaml"),
	})
	if err != nil {
		t.Fatalf("RunTest() error = %v, report = %+v", err, report)
	}
	normalized := normalizeReportDurations(report)
	var buf bytes.Buffer
	if err := RenderTestReport(&buf, true, normalized); err != nil {
		t.Fatal(err)
	}
	assertGoldenJSON(t, testdataPath("golden", "test.json"), buf.Bytes())
}

func TestRunTestFailures(t *testing.T) {
	t.Parallel()

	if _, err := RunTest(context.Background(), TestOptions{}); err == nil {
		t.Fatal("expected error for blank pack path")
	}
	if _, err := RunTest(context.Background(), TestOptions{Path: testdataPath("packs", "pagerduty.yaml"), Shard: "9/2"}); err == nil {
		t.Fatal("expected error for bad shard")
	}
	if _, err := RunTest(context.Background(), TestOptions{Path: filepath.Join(t.TempDir(), "missing.yaml")}); err == nil {
		t.Fatal("expected error for missing path")
	}
	if _, err := RunTest(context.Background(), TestOptions{
		Path:         testdataPath(),
		FixturesPath: testdataPath("packs", "pagerduty.fixtures.yaml"),
	}); err == nil {
		t.Fatal("expected error when --fixtures is set with a corpus directory")
	}

	dir := t.TempDir()
	packPath := filepath.Join(dir, "pagerduty.yaml")
	raw, err := os.ReadFile(testdataPath("packs", "pagerduty.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(packPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	badFixtures := filepath.Join(dir, "bad.fixtures.yaml")
	if err := os.WriteFile(badFixtures, []byte(`schema_version: 1
positive:
  - id: fail-pos
    cassette: missing.yaml
    expect_facts:
      incident_routing.observed_pagerduty_service: 1
`), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := RunTest(context.Background(), TestOptions{
		Path:         packPath,
		FixturesPath: badFixtures,
	})
	if err == nil || report.Passed() {
		t.Fatalf("expected failed conformance report, got (%+v, %v)", report, err)
	}
	if report.Suite != conformance.SuiteName || len(report.Checks) == 0 {
		t.Fatalf("failed report missing suite/checks: %+v", report)
	}
	var textBuf, jsonBuf bytes.Buffer
	if renderErr := RenderTestReport(&textBuf, false, report); renderErr != nil {
		t.Fatal(renderErr)
	}
	if !strings.Contains(textBuf.String(), "[FAILED]") {
		t.Fatalf("failed report text = %q", textBuf.String())
	}
	if renderErr := RenderTestReport(&jsonBuf, true, report); renderErr != nil {
		t.Fatal(renderErr)
	}
	if !strings.Contains(jsonBuf.String(), `"status": "failed"`) {
		t.Fatalf("failed report json = %q", jsonBuf.String())
	}
}

func normalizeReportDurations(report conformance.Report) conformance.Report {
	report.DurationMs = 0
	for i := range report.Checks {
		report.Checks[i].DurationMs = 0
	}
	return report
}
