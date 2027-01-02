// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/rulepack"
)

const samplePackYAML = `api_version: correlation-pack/v1
metadata:
  name: ec2_uses_profile
  version: 1.0.0
  domain: aws_resource_relationship
  description: Joins an EC2 instance to its IAM instance profile.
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
  - name: explain-ec2-uses-profile
    kind: explain
    for: admit-ec2-uses-profile
    message: instance launched with profile
    fields:
      profile_arn: {ref: key}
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

func writePackFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func samplePackDigest(t *testing.T) string {
	t.Helper()
	p, err := rulepack.Decode([]byte(samplePackYAML))
	if err != nil {
		t.Fatalf("decode sample pack: %v", err)
	}
	digest, err := p.Digest()
	if err != nil {
		t.Fatalf("digest sample pack: %v", err)
	}
	return digest
}

func TestValidateSingleFileAndJSON(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)

	report, err := Validate(ValidateOptions{Path: packPath})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if !report.Valid || len(report.Packs) != 1 {
		t.Fatalf("Validate() report = %+v", report)
	}
	got := report.Packs[0]
	if got.Name != "ec2_uses_profile" || got.Version != "1.0.0" || got.Domain != "aws_resource_relationship" || got.RuleCount != 6 {
		t.Fatalf("unexpected pack metadata: %+v", got)
	}
	if !strings.HasPrefix(got.Digest, "sha256:") {
		t.Fatalf("digest = %q, want sha256:", got.Digest)
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderValidate(&textBuf, false, report); err != nil {
		t.Fatalf("RenderValidate(text): %v", err)
	}
	if !strings.Contains(textBuf.String(), "VALID ") || !strings.Contains(textBuf.String(), "ec2_uses_profile") {
		t.Fatalf("text output = %q", textBuf.String())
	}
	if err := RenderValidate(&jsonBuf, true, report); err != nil {
		t.Fatalf("RenderValidate(json): %v", err)
	}
	var decoded ValidateReport
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal json output: %v", err)
	}
	if !decoded.Valid || len(decoded.Packs) != 1 || decoded.Packs[0].Digest != got.Digest {
		t.Fatalf("decoded JSON report = %+v", decoded)
	}
}

func TestValidateDirectoryAndManifest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)
	writePackFile(t, dir, "ec2_uses_profile.fixtures.yaml", "schema_version: 1\n")
	writePackFile(t, dir, "README.md", "ignored")
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o750); err != nil {
		t.Fatal(err)
	}

	digest := samplePackDigest(t)
	manifestYAML := `api_version: rule-pack-manifest/v1
packs:
  - file: ec2_uses_profile.yaml
    digest: ` + digest + `
    domain: aws_resource_relationship
    worker_lane: cloud_relationship
    grants:
      labels: [EC2Instance, IAMInstanceProfile]
      edge_types: [USES_PROFILE]
    edges:
      USES_PROFILE:
        source_label: EC2Instance
        source_key: arn
        target_label: IAMInstanceProfile
        target_key: arn
`
	manifestPath := writePackFile(t, dir, "manifest.yaml", manifestYAML)

	report, err := Validate(ValidateOptions{Path: dir, ManifestPath: manifestPath})
	if err != nil {
		t.Fatalf("Validate(dir + manifest) error = %v", err)
	}
	if !report.Valid || report.Manifest == nil || !report.Manifest.Valid || report.Manifest.PackCount != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}

	var buf bytes.Buffer
	if err := RenderValidate(&buf, false, report); err != nil {
		t.Fatalf("RenderValidate: %v", err)
	}
	if !strings.Contains(buf.String(), "VALID manifest") {
		t.Fatalf("output missing valid manifest line: %q", buf.String())
	}

	// Single file + manifest also succeeds.
	singleReport, err := Validate(ValidateOptions{Path: packPath, ManifestPath: manifestPath})
	if err != nil || !singleReport.Valid {
		t.Fatalf("Validate(single + manifest) = (%+v, %v)", singleReport, err)
	}
}

func TestValidateErrors(t *testing.T) {
	t.Parallel()

	t.Run("blank path", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{}); err == nil {
			t.Fatal("expected error for blank path")
		}
	})

	t.Run("missing path", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{Path: filepath.Join(t.TempDir(), "missing.yaml")}); err == nil {
			t.Fatal("expected error for missing path")
		}
	})

	t.Run("empty dir", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{Path: t.TempDir()}); err == nil {
			t.Fatal("expected error for directory with no pack files")
		}
	})

	t.Run("invalid pack yaml", func(t *testing.T) {
		dir := t.TempDir()
		bad := writePackFile(t, dir, "bad.yaml", "api_version: wrong/v1\n")
		report, err := Validate(ValidateOptions{Path: bad})
		if err == nil || report.Valid {
			t.Fatalf("expected invalid report, got (%+v, %v)", report, err)
		}
		var buf bytes.Buffer
		if renderErr := RenderValidate(&buf, false, report); renderErr != nil {
			t.Fatal(renderErr)
		}
		if !strings.Contains(buf.String(), "INVALID ") {
			t.Fatalf("expected INVALID line, got %q", buf.String())
		}
	})

	t.Run("manifest digest and domain mismatch", func(t *testing.T) {
		dir := t.TempDir()
		packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)
		wrongDigest := "sha256:" + strings.Repeat("a", 64)
		manifestYAML := `api_version: rule-pack-manifest/v1
packs:
  - file: ec2_uses_profile.yaml
    digest: ` + wrongDigest + `
    domain: wrong_domain
    worker_lane: cloud_relationship
    grants:
      labels: [EC2Instance, IAMInstanceProfile]
      edge_types: [USES_PROFILE]
    edges:
      USES_PROFILE:
        source_label: EC2Instance
        source_key: arn
        target_label: IAMInstanceProfile
        target_key: arn
`
		manifestPath := writePackFile(t, dir, "manifest.yaml", manifestYAML)
		report, err := Validate(ValidateOptions{Path: packPath, ManifestPath: manifestPath})
		if err == nil || report.Valid || report.Manifest == nil || report.Manifest.Valid {
			t.Fatalf("expected manifest mismatch failure, got (%+v, %v)", report, err)
		}
		if !strings.Contains(report.Manifest.Error, "digest") || !strings.Contains(report.Manifest.Error, "domain") {
			t.Fatalf("manifest error = %q, want digest and domain mismatch", report.Manifest.Error)
		}
		var buf bytes.Buffer
		if renderErr := RenderValidate(&buf, false, report); renderErr != nil {
			t.Fatal(renderErr)
		}
		if !strings.Contains(buf.String(), "INVALID manifest") {
			t.Fatalf("expected INVALID manifest line, got %q", buf.String())
		}
	})

	t.Run("manifest missing referenced pack and bad manifest file", func(t *testing.T) {
		dir := t.TempDir()
		packPath := writePackFile(t, dir, "ec2_uses_profile.yaml", samplePackYAML)
		missingManifest := filepath.Join(dir, "nope.yaml")
		if _, err := Validate(ValidateOptions{Path: packPath, ManifestPath: missingManifest}); err == nil {
			t.Fatal("expected error for missing manifest")
		}
		badManifest := writePackFile(t, dir, "bad-manifest.yaml", "api_version: wrong/v1\n")
		if _, err := Validate(ValidateOptions{Path: packPath, ManifestPath: badManifest}); err == nil {
			t.Fatal("expected error for invalid manifest")
		}
		otherManifest := writePackFile(t, dir, "other.yaml", `api_version: rule-pack-manifest/v1
packs:
  - file: other_pack.yaml
    domain: aws_resource_relationship
    worker_lane: cloud_relationship
    grants: {}
`)
		if _, err := Validate(ValidateOptions{Path: packPath, ManifestPath: otherManifest}); err == nil {
			t.Fatal("expected error when single pack not referenced by manifest")
		}
		if _, err := Validate(ValidateOptions{Path: dir, ManifestPath: otherManifest}); err == nil {
			t.Fatal("expected error when dir misses pack referenced by manifest")
		}
	})
}
