// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/rulepack"
	"github.com/eshu-hq/eshu-sdk/rulepack/conformance"
	"github.com/eshu-hq/eshu-sdk/rulepack/evaluator"
)

func writeSampleFixtures(t *testing.T, dir, fileName string) string {
	t.Helper()
	p, err := rulepack.Decode([]byte(samplePackYAML))
	if err != nil {
		t.Fatal(err)
	}
	res, err := evaluator.Evaluate(p, []evaluator.Fact{
		{ID: "i-1", Kind: "aws_ec2_instance", ScopeID: "acct", Attributes: map[string]any{"arn": "arn:i1", "iam_instance_profile_arn": "arn:p1"}},
		{ID: "p-1", Kind: "aws_iam_instance_profile", ScopeID: "acct", Attributes: map[string]any{"arn": "arn:p1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	retractKey := res.Decisions[0].RetractionKey

	fixturesYAML := `schema_version: 1
positive:
  - id: pos-admit
    facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, truth_level: partial, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:p1"}}
      - {id: p-1, kind: aws_iam_instance_profile, scope_id: acct, attributes: {arn: "arn:p1"}}
    expect_intent_kinds: [edge, admission_decision]
    expect_truth_level: partial
    expect_clamped: true
negative:
  - id: neg-missing
    facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:missing"}}
    expect_state: missing_evidence
ambiguous:
  - id: ambig-dup
    facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:p1"}}
      - {id: p-1, kind: aws_iam_instance_profile, scope_id: acct, attributes: {arn: "arn:p1"}}
      - {id: p-2, kind: aws_iam_instance_profile, scope_id: acct, attributes: {arn: "arn:p1"}}
    expect_reason: index_ambiguous
retraction:
  - id: retract-tombstone
    initial_facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:p1"}}
      - {id: i-2, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i2", iam_instance_profile_arn: "arn:p1"}}
      - {id: p-1, kind: aws_iam_instance_profile, scope_id: acct, attributes: {arn: "arn:p1"}}
    remaining_facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, tombstone: true, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:p1"}}
      - {id: i-2, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i2", iam_instance_profile_arn: "arn:p1"}}
      - {id: p-1, kind: aws_iam_instance_profile, scope_id: acct, attributes: {arn: "arn:p1"}}
    retract_left_id: i-1
    sibling_left_id: i-2
    expected_retraction_key: "` + retractKey + `"
`
	return writePackFile(t, dir, fileName, fixturesYAML)
}

func TestListCellsTextJSONAndShard(t *testing.T) {
	t.Parallel()

	var textBuf bytes.Buffer
	if err := ListCells(&textBuf, false, ""); err != nil {
		t.Fatalf("ListCells(text): %v", err)
	}
	lines := strings.Split(strings.TrimSpace(textBuf.String()), "\n")
	if len(lines) != 6 || lines[0] != conformance.CellSchemaValidation || lines[5] != conformance.CellRetractionLifecycle {
		t.Fatalf("ListCells lines = %v", lines)
	}

	var jsonBuf bytes.Buffer
	if err := ListCells(&jsonBuf, true, "1/3"); err != nil {
		t.Fatalf("ListCells(json shard): %v", err)
	}
	var out CellsOutput
	if err := json.Unmarshal(jsonBuf.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal cells: %v", err)
	}
	if out.Suite != conformance.SuiteName || out.Shard != "1/3" || len(out.Cells) != 2 {
		t.Fatalf("unexpected sharded cells output: %+v", out)
	}

	if err := ListCells(&textBuf, false, "bad"); err == nil {
		t.Fatal("expected error for bad shard")
	}
}

func TestRunTestAllCellsShardsAndFixturesDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)
	fixturesPath := writeSampleFixtures(t, dir, "ec2_uses_profile.fixtures.yaml")

	report, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: fixturesPath,
	})
	if err != nil {
		t.Fatalf("RunTest() error = %v, report = %+v", err, report)
	}
	if !report.Passed() || len(report.Checks) != 6 {
		t.Fatalf("RunTest() report = %+v", report)
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderTestReport(&textBuf, false, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textBuf.String(), "passed=6 failed=0") || !strings.Contains(textBuf.String(), "[PASSED] retraction-lifecycle") {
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

	// Shard 2/3 selects 2 cells.
	shardReport, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: fixturesPath,
		Shard:        "2/3",
	})
	if err != nil || len(shardReport.Checks) != 2 {
		t.Fatalf("sharded RunTest = (%+v, %v)", shardReport, err)
	}

	// Fixtures directory containing <pack>.fixtures.yaml.
	fixDir := filepath.Join(dir, "fxdir")
	if err := os.MkdirAll(fixDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeSampleFixtures(t, fixDir, "ec2_uses_profile.fixtures.yaml")
	dirReport, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: fixDir,
	})
	if err != nil || !dirReport.Passed() {
		t.Fatalf("fixtures dir RunTest = (%+v, %v)", dirReport, err)
	}

	// Fixtures directory containing a single differently-named *.fixtures.yaml.
	otherFixDir := filepath.Join(dir, "otherfx")
	if err := os.MkdirAll(otherFixDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeSampleFixtures(t, otherFixDir, "custom.fixtures.yaml")
	otherReport, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: otherFixDir,
	})
	if err != nil || !otherReport.Passed() {
		t.Fatalf("custom fixtures dir RunTest = (%+v, %v)", otherReport, err)
	}

	// Fixtures directory containing corpus.yaml directly.
	corpusDir := filepath.Join(dir, "corpusdir")
	if err := os.MkdirAll(corpusDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeSampleFixtures(t, corpusDir, "corpus.yaml")
	corpusReport, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: corpusDir,
	})
	if err != nil || !corpusReport.Passed() {
		t.Fatalf("corpus dir RunTest = (%+v, %v)", corpusReport, err)
	}
}

func TestRunTestFailures(t *testing.T) {
	t.Parallel()

	if _, err := RunTest(context.Background(), TestOptions{}); err == nil {
		t.Fatal("expected error for blank pack path")
	}

	dir := t.TempDir()
	packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)
	if _, err := RunTest(context.Background(), TestOptions{PackPath: packPath, Shard: "9/2"}); err == nil {
		t.Fatal("expected error for bad shard")
	}

	// Failing conformance case returns non-nil error and populated failed cell.
	badFixtures := writePackFile(t, dir, "bad.fixtures.yaml", `schema_version: 1
positive:
  - id: fail-pos
    facts:
      - {id: i-1, kind: aws_ec2_instance, scope_id: acct, attributes: {arn: "arn:i1", iam_instance_profile_arn: "arn:missing"}}
    expect_intent_kinds: [edge]
`)
	report, err := RunTest(context.Background(), TestOptions{
		PackPath:     packPath,
		FixturesPath: badFixtures,
	})
	if err == nil || report.Passed() {
		t.Fatalf("expected failed conformance report, got (%+v, %v)", report, err)
	}
	var buf bytes.Buffer
	if renderErr := RenderTestReport(&buf, false, report); renderErr != nil {
		t.Fatal(renderErr)
	}
	if !strings.Contains(buf.String(), "[FAILED]") || !strings.Contains(buf.String(), "error=") {
		t.Fatalf("failed report text = %q", buf.String())
	}
}
