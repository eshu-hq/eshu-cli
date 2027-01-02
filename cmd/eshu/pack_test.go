// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/rulepack"
	"github.com/eshu-hq/eshu-sdk/rulepack/evaluator"
	"github.com/spf13/cobra"
)

const testCLISamplePackYAML = `api_version: correlation-pack/v1
metadata:
  name: ec2_uses_profile
  version: 1.0.0
  domain: aws_resource_relationship
  owner: eshu-core
tie_policy: abstain_ambiguous
truth_ceiling: derived
limits:
  max_rules: 16
  max_matches: 4
  max_for_each: 16
  max_intents: 1000
  max_expression_depth: 6
  max_input_facts: 10000
inputs:
  - name: instances
    fact_kind: aws_ec2_instance
  - name: profiles
    fact_kind: aws_iam_instance_profile
indexes:
  - name: profiles_by_arn
    rule: extract-profile-arn
    conflict_policy: mark_ambiguous
rules:
  - name: extract-instance-profile-arn
    kind: extract_key
    input: instances
    key:
      ref: fact.attributes.iam_instance_profile_arn
      normalize: [{op: trim}]
  - name: extract-profile-arn
    kind: extract_key
    input: profiles
    key:
      ref: fact.attributes.arn
      normalize: [{op: trim}]
  - name: match-instance-to-profile
    kind: match
    left: extract-instance-profile-arn
    index: profiles_by_arn
    max_matches: 2
  - name: admit-ec2-uses-profile
    kind: admit
    match: match-instance-to-profile
    when:
      op: equals
      left: {ref: key}
      right: {ref: right.attributes.arn, normalize: [{op: trim}]}
    confidence: 0.95
    min_confidence: 0.9
  - name: derive-ec2-uses-profile
    kind: derive
    from: admit-ec2-uses-profile
    emit: [uses-profile-edge]
outputs:
  - name: uses-profile-edge
    kind: edge
    label: USES_PROFILE
    from: {ref: left.attributes.arn}
    to: {ref: right.attributes.arn}
    properties:
      source_fact: {ref: left.id}
    truth_level: derived
retraction:
  key:
    stable_id:
      namespace: ec2_uses_profile
      parts: [{ref: left.id}]
`

func newTestPackSubcommand(t *testing.T, args ...string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	leaf, _, err := newPackCommand().Find(args)
	if err != nil || leaf == nil {
		t.Fatalf("find pack %v: %v", args, err)
	}
	var stdout bytes.Buffer
	leaf.SetOut(&stdout)
	leaf.SetErr(&bytes.Buffer{})
	leaf.SetIn(strings.NewReader(""))
	return leaf, &stdout
}

func writePackTestFixtureSet(t *testing.T) (dir, packPath, fixturesPath, factsPath string) {
	t.Helper()
	dir = t.TempDir()
	packPath = filepath.Join(dir, "ec2_uses_profile.yaml")
	if err := os.WriteFile(packPath, []byte(testCLISamplePackYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := rulepack.Decode([]byte(testCLISamplePackYAML))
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
    expected_retraction_key: "` + res.Decisions[0].RetractionKey + `"
`
	fixturesPath = filepath.Join(dir, "ec2_uses_profile.fixtures.yaml")
	if err := os.WriteFile(fixturesPath, []byte(fixturesYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	factsPath = filepath.Join(dir, "facts.json")
	factsJSON := `[{"id":"i-1","kind":"aws_ec2_instance","scope_id":"acct","attributes":{"arn":"arn:i1","iam_instance_profile_arn":"arn:p1"}},{"id":"p-1","kind":"aws_iam_instance_profile","scope_id":"acct","attributes":{"arn":"arn:p1"}}]`
	if err := os.WriteFile(factsPath, []byte(factsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, packPath, fixturesPath, factsPath
}

func TestPackCommandsRegistered(t *testing.T) {
	lockCommandTree(t)
	for _, args := range [][]string{
		{"pack"},
		{"pack", "validate"},
		{"pack", "test"},
		{"pack", "diff"},
	} {
		cmd, _, err := rootCmd.Find(args)
		if err != nil || cmd == nil || cmd.Name() != args[len(args)-1] {
			t.Fatalf("command %v not registered (err=%v)", args, err)
		}
	}
}

func TestPackValidateCommand(t *testing.T) {
	_, packPath, _, _ := writePackTestFixtureSet(t)

	cmd, stdout := newTestPackSubcommand(t, "validate")
	setCmdFlags(t, cmd, map[string]string{"json": "true"})
	if err := cmd.RunE(cmd, []string{packPath}); err != nil {
		t.Fatalf("pack validate error = %v", err)
	}
	if !strings.Contains(stdout.String(), `"valid": true`) {
		t.Fatalf("stdout = %q", stdout.String())
	}

	badPath := filepath.Join(filepath.Dir(packPath), "bad.yaml")
	if err := os.WriteFile(badPath, []byte("api_version: invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badCmd, badOut := newTestPackSubcommand(t, "validate")
	if err := badCmd.RunE(badCmd, []string{badPath}); err == nil {
		t.Fatal("expected error for invalid pack")
	}
	if !strings.Contains(badOut.String(), "INVALID ") {
		t.Fatalf("badOut = %q", badOut.String())
	}
}

func TestPackTestCommand(t *testing.T) {
	_, packPath, fixturesPath, _ := writePackTestFixtureSet(t)

	// --list-cells requires no path arg.
	listCmd, listOut := newTestPackSubcommand(t, "test")
	setCmdFlags(t, listCmd, map[string]string{"list-cells": "true"})
	if err := listCmd.RunE(listCmd, nil); err != nil {
		t.Fatalf("pack test --list-cells error = %v", err)
	}
	if !strings.Contains(listOut.String(), "retraction-lifecycle") {
		t.Fatalf("listOut = %q", listOut.String())
	}

	// Missing path without --list-cells errors cleanly.
	noArgCmd, _ := newTestPackSubcommand(t, "test")
	if err := noArgCmd.RunE(noArgCmd, nil); err == nil {
		t.Fatal("expected error when pack path missing without --list-cells")
	}

	// Full 6-cell run with --fixtures and --json.
	runCmd, runOut := newTestPackSubcommand(t, "test")
	setCmdFlags(t, runCmd, map[string]string{
		"fixtures": fixturesPath,
		"json":     "true",
	})
	if err := runCmd.RunE(runCmd, []string{packPath}); err != nil {
		t.Fatalf("pack test error = %v\n%s", err, runOut.String())
	}
	if !strings.Contains(runOut.String(), `"status": "passed"`) {
		t.Fatalf("runOut = %q", runOut.String())
	}
}

func TestPackDiffCommandOfflineRemoteAndMutualExclusion(t *testing.T) {
	_, packPath, _, factsPath := writePackTestFixtureSet(t)

	// Offline mode with --facts.
	offCmd, offOut := newTestPackSubcommand(t, "diff")
	setCmdFlags(t, offCmd, map[string]string{
		"facts": factsPath,
		"json":  "true",
	})
	if err := offCmd.RunE(offCmd, []string{packPath}); err != nil {
		t.Fatalf("pack diff offline error = %v", err)
	}
	if !strings.Contains(offOut.String(), `"added_intents": 2`) {
		t.Fatalf("offOut = %q", offOut.String())
	}

	// Mutual exclusion: both --facts and --service-url fails cleanly.
	bothCmd, _ := newTestPackSubcommand(t, "diff")
	setCmdFlags(t, bothCmd, map[string]string{
		"facts":       factsPath,
		"service-url": "http://127.0.0.1:8080",
	})
	if err := bothCmd.RunE(bothCmd, []string{packPath}); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("expected mutual exclusion error, got %v", err)
	}

	// Remote HTTP mode posts to /api/v0/rule-packs/diff.
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"added":1,"removed":0},"truth":{},"error":null}`))
	}))
	defer srv.Close()

	tokenVal := "pack-diff-auth-val"
	remCmd, remOut := newTestPackSubcommand(t, "diff")
	setCmdFlags(t, remCmd, map[string]string{
		"service-url": srv.URL,
		"api-key":     tokenVal,
		"json":        "true",
	})
	if err := remCmd.RunE(remCmd, []string{packPath}); err != nil {
		t.Fatalf("pack diff remote error = %v", err)
	}
	if gotPath != "/api/v0/rule-packs/diff" || gotAuth != "Bearer "+tokenVal {
		t.Fatalf("gotPath=%q gotAuth=%q", gotPath, gotAuth)
	}
	if gotBody["pack_name"] != "ec2_uses_profile" || gotBody["pack_yaml"] == "" {
		t.Fatalf("gotBody = %+v", gotBody)
	}
	if !strings.Contains(remOut.String(), `"mode": "remote"`) {
		t.Fatalf("remOut = %q", remOut.String())
	}

	// Remote 404 returns helpful error.
	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`not found`))
	}))
	defer srv404.Close()

	errCmd, _ := newTestPackSubcommand(t, "diff")
	setCmdFlags(t, errCmd, map[string]string{"service-url": srv404.URL})
	if err := errCmd.RunE(errCmd, []string{packPath}); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("expected HTTP 404 error, got %v", err)
	}
}
