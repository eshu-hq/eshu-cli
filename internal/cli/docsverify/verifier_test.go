// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifierAllClaimTypesPositiveNegativeAndUnsupported(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "deploy"), 0o700); err != nil {
		t.Fatalf("mkdir deploy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "deploy", "compose.yaml"), []byte("services:\n  api:\n    image: ghcr.io/eshu-hq/api:v1.2.3\n"), 0o600); err != nil {
		t.Fatalf("write compose: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "terraform"), 0o700); err != nil {
		t.Fatalf("mkdir terraform: %v", err)
	}
	tfContent := `resource "aws_s3_bucket" "logs" {}
data "aws_iam_policy_document" "reader" {}
module "network" {
  source = "./modules/net"
}
`
	if err := os.WriteFile(filepath.Join(root, "terraform", "main.tf"), []byte(tfContent), 0o600); err != nil {
		t.Fatalf("write main.tf: %v", err)
	}

	docPath := filepath.Join(root, "docs", "guide.md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0o700); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	md := strings.Join([]string{
		"# Verification Guide",
		"Core command: `eshu mcp start` and CLI command: `eshu demo up` and arg cmd: `eshu index ./repo` and dot cmd: `eshu index .`",
		"Unknown command: `eshu bogus-cmd`",
		"Valid endpoints: `POST /mcp` and `GET /api/v0/repositories/my-repo/stats?foo=1`",
		"Bogus endpoint: `GET /api/v0/does-not-exist`",
		"Valid env: `ESHU_SERVICE_URL` and unknown env: `ESHU_UNKNOWN_MAGIC_VAR`",
		"Valid local path: [compose](deploy/compose.yaml) and missing local path: `deploy/missing.yaml`",
		"Escaping path: `../../etc/passwd.yaml`",
		"Valid image: `ghcr.io/eshu-hq/api:v1.2.3` and missing image: `ghcr.io/eshu-hq/ghost:v9.9.9`",
		"Valid TF: `terraform/aws_s3_bucket.logs` and `terraform/data.aws_iam_policy_document.reader` and `terraform/module.network`",
		"Missing TF: `terraform/aws_s3_bucket.missing`",
		"Unsupported shell: `kubectl get pods`",
	}, "\n") + "\n"
	if err := os.WriteFile(docPath, []byte(md), 0o600); err != nil {
		t.Fatalf("write guide.md: %v", err)
	}

	fixedNow := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	res, err := Verify(context.Background(), VerifyOptions{
		Path:             docPath,
		Limit:            10,
		MaxDocumentBytes: 64 * 1024,
		Scope:            "test-scope",
	}, Deps{
		CommandTruth: func() []CommandTruth {
			return []CommandTruth{
				{Path: []string{"demo", "up"}, AllowsArgs: false},
			}
		},
		Now:                    func() time.Time { return fixedNow },
		ContainerImageResolver: LocalContainerImageResolver(docPath),
	})
	if err != nil {
		t.Fatalf("Verify error = %v", err)
	}

	byClaim := map[string]VerificationFinding{}
	for _, f := range res.Verification.Findings {
		byClaim[f.ClaimType+":"+f.NormalizedClaim] = f
	}

	assertStatus := func(key, want string) {
		t.Helper()
		f, ok := byClaim[key]
		if !ok {
			t.Fatalf("missing finding for %q; got keys: %v", key, findingKeys(byClaim))
		}
		if f.Status != want {
			t.Fatalf("finding %q status = %q, want %q", key, f.Status, want)
		}
		if f.ClaimByteLength <= 0 {
			t.Fatalf("finding %q missing byte window (offset=%d len=%d)", key, f.ClaimByteOffset, f.ClaimByteLength)
		}
	}

	assertStatus("cli_command:mcp start", VerificationStatusValid)
	assertStatus("cli_command:demo up", VerificationStatusValid)
	assertStatus("cli_command:index", VerificationStatusValid)
	assertStatus("cli_command:index /repo", VerificationStatusValid)
	assertStatus("cli_command:bogus-cmd", VerificationStatusContradicted)
	assertStatus("http_endpoint:POST /mcp", VerificationStatusValid)
	assertStatus("http_endpoint:GET /api/v0/repositories/my-repo/stats", VerificationStatusValid)
	assertStatus("http_endpoint:GET /api/v0/does-not-exist", VerificationStatusContradicted)
	assertStatus("environment_variable:ESHU_SERVICE_URL", VerificationStatusValid)
	assertStatus("environment_variable:ESHU_UNKNOWN_MAGIC_VAR", VerificationStatusMissingEvidence)
	assertStatus("local_path:deploy/compose.yaml", VerificationStatusValid)
	assertStatus("local_path:deploy/missing.yaml", VerificationStatusContradicted)
	assertStatus("local_path:../../etc/passwd.yaml", VerificationStatusMissingEvidence)
	assertStatus("container_image_ref:ghcr.io/eshu-hq/api:v1.2.3", VerificationStatusValid)
	assertStatus("container_image_ref:ghcr.io/eshu-hq/ghost:v9.9.9", VerificationStatusContradicted)
	assertStatus("terraform_address:aws_s3_bucket.logs", VerificationStatusValid)
	assertStatus("terraform_address:data.aws_iam_policy_document.reader", VerificationStatusValid)
	assertStatus("terraform_address:module.network", VerificationStatusValid)
	assertStatus("terraform_address:aws_s3_bucket.missing", VerificationStatusContradicted)
	assertStatus("shell_command:kubectl", VerificationStatusUnsupportedClaimType)

	if res.Verification.Summary.Contradicted != 5 {
		t.Fatalf("contradicted = %d, want 5", res.Verification.Summary.Contradicted)
	}
	if res.Verification.Summary.UnsupportedClaimType != 1 {
		t.Fatalf("unsupported = %d, want 1", res.Verification.Summary.UnsupportedClaimType)
	}
	if res.Verification.Summary.EvidencePackets != len(res.Verification.Findings) {
		t.Fatalf("evidence_packets = %d, want %d", res.Verification.Summary.EvidencePackets, len(res.Verification.Findings))
	}

	var textBuf bytes.Buffer
	if err := RenderText(&textBuf, res.Verification); err != nil {
		t.Fatalf("RenderText error = %v", err)
	}
	text := textBuf.String()
	if !strings.HasPrefix(text, "Docs verify: documents=1 ") || !strings.Contains(text, "contradicted=5") {
		t.Fatalf("unexpected RenderText output:\n%s", text)
	}
	if strings.Contains(text, "mcp start") {
		t.Fatalf("RenderText should omit valid findings, got:\n%s", text)
	}
	if !strings.Contains(text, "- contradicted cli_command bogus-cmd\n") {
		t.Fatalf("RenderText missing contradicted finding:\n%s", text)
	}

	env := NewEnvelope(res.Verification, errors.New("contradicted"))
	var jsonBuf bytes.Buffer
	if err := WriteJSON(&jsonBuf, env); err != nil {
		t.Fatalf("WriteJSON error = %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	truthMap, ok := decoded["truth"].(map[string]any)
	if !ok || truthMap["capability"] != "documentation.verify" {
		t.Fatalf("unexpected truth block: %+v", decoded["truth"])
	}
	errMap, ok := decoded["error"].(map[string]any)
	if !ok || errMap["code"] != "documentation_verification_failed" {
		t.Fatalf("unexpected error block: %+v", decoded["error"])
	}
}

func TestVerifierNilResolversTruncationAndContextCancel(t *testing.T) {
	t.Parallel()

	v := NewVerifier(VerifierOptions{
		MaxDocuments:     1,
		MaxDocumentBytes: 80,
	})
	docs := []DocumentInput{
		{
			Path:    "a.md",
			Content: "`deploy/a.yaml` `ghcr.io/org/app:v1` `terraform/aws_s3_bucket.b` " + strings.Repeat("x", 100),
		},
		{
			Path:    "b.md",
			Content: "`eshu version`",
		},
	}
	res, err := v.Verify(context.Background(), docs)
	if err != nil {
		t.Fatalf("Verify error = %v", err)
	}
	if !res.Truncated {
		t.Fatal("expected Truncated=true when document count and bytes exceed limits")
	}
	for _, f := range res.Findings {
		if f.Status != VerificationStatusUnsupportedClaimType {
			t.Fatalf("nil resolver claim %s status = %q, want unsupported_claim_type", f.ClaimType, f.Status)
		}
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := v.Verify(canceled, docs); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context err = %v, want context.Canceled", err)
	}
}

func TestNormalizeHelpersAndEdgeCases(t *testing.T) {
	t.Parallel()

	if got := NormalizeImageTruthMode("  API "); got != "api" {
		t.Fatalf("NormalizeImageTruthMode = %q, want api", got)
	}
	if got := NormalizeImageTruthMode(""); got != "auto" {
		t.Fatalf("NormalizeImageTruthMode empty = %q, want auto", got)
	}

	digest := "ghcr.io/eshu-hq/api@sha256:" + strings.Repeat("a", 64)
	if got := NormalizeContainerImageRefClaim(digest); got != digest {
		t.Fatalf("digest normalization = %q, want %q", got, digest)
	}
	if got := NormalizeContainerImageRefClaim("https://example.com/a:b"); got != "" {
		t.Fatalf("expected URL rejected, got %q", got)
	}
	if got := NormalizeContainerImageRefClaim("localhost:8080"); got != "" {
		t.Fatalf("expected host:port rejected, got %q", got)
	}
	if got := normalizeInlineContainerImageRefClaim("internal/foo.go:42"); got != "" {
		t.Fatalf("expected file:line rejected, got %q", got)
	}
	if got := ContainerImageRefsFromText("FROM ${BASE_IMAGE:-ghcr.io/eshu-hq/base:v2}\nimage: alpine:3.20\n"); len(got) != 2 {
		t.Fatalf("ContainerImageRefsFromText = %v, want 2 refs", got)
	}
	if got := NormalizeTerraformAddressClaim("terraform/notprovider_thing.foo"); got != "" {
		t.Fatalf("expected unknown provider rejected, got %q", got)
	}
	if got := NormalizeTerraformAddressClaim("module.vpc"); got != "module.vpc" {
		t.Fatalf("module address = %q, want module.vpc", got)
	}
	if got := normalizeLocalPathClaim("https://example.com/deploy/a.yaml"); got != "" {
		t.Fatalf("expected URL rejected as local path, got %q", got)
	}
	if got := normalizeLocalPathClaim("/etc/hosts.yaml"); got != "" {
		t.Fatalf("expected absolute path rejected, got %q", got)
	}
	if got := normalizeLocalPathClaim("~/deploy/a.yaml"); got != "" {
		t.Fatalf("expected home path rejected, got %q", got)
	}
	if got := normalizeLocalPathClaim("deploy/*.yaml"); got != "" {
		t.Fatalf("expected glob rejected, got %q", got)
	}

	env := NewEnvelope(VerificationResult{}, nil)
	if env.Error != nil || env.Data.Findings == nil || env.Data.EvidencePackets == nil {
		t.Fatalf("unexpected empty envelope: %+v", env)
	}
	if truthLevelConfidence(TruthLevelExact) != 1 || truthLevelConfidence(TruthLevelDerived) != 0.5 || truthLevelConfidence("other") != 0.25 {
		t.Fatal("unexpected truthLevelConfidence values")
	}
}

func findingKeys(m map[string]VerificationFinding) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
