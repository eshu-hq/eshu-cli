// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const testCLIRegistryIndexYAML = `apiVersion: eshu.dev/community-extension-index/v1alpha1
kind: CommunityExtensionIndex
entries:
  - componentId: dev.eshu.examples.pagerduty
    publisher: eshu-hq
    version: 0.1.0
    lifecycleChannel: experimental
    installable: false
    manifestDigest: sha256:931054e589cd0426749be92cd988bb53ebce4832593eb4c19049275987025621
    artifacts:
      - image: ghcr.io/eshu-hq/examples/pagerduty-reference-collector@sha256:1111111111111111111111111111111111111111111111111111111111111111
    compatibleCore: ">=0.0.5 <0.2.0"
    componentType: collector
    collectorKinds:
      - pagerduty
    emittedFacts:
      - kind: dev.eshu.examples.pagerduty.incident
        schemaVersions: ["1.0.0"]
        sourceConfidence: ["reported"]
    consumerContracts:
      reducer:
        phases: ["source_evidence_only:no_graph_truth"]
    telemetry:
      metricsPrefix: eshu_dp_example_pagerduty_
    source:
      repository: https://github.com/eshu-hq/eshu/tree/main/examples/collector-extensions/pagerduty
    review:
      pr: https://github.com/eshu-hq/eshu/issues/3233
    provenance:
      required: true
      mode: sigstore
      signature: sigstore:pending
    conformance:
      schemaVersion: eshu.extension.conformance.v1
      status: passed
      proofUri: local://examples/collector-extensions/pagerduty/testdata/fixtures/complete-result.json
    publication:
      status: draft
    compatibilityBadge:
      manifestApiVersion: eshu.dev/v1alpha1
      manifestDigest: sha256:931054e589cd0426749be92cd988bb53ebce4832593eb4c19049275987025621
      compatibleCore: ">=0.0.5 <0.2.0"
      artifactDigest: sha256:1111111111111111111111111111111111111111111111111111111111111111
      signatureStatus: pending
      provenanceStatus: pending
      runtimeProtocol: collector-sdk/v1alpha1
      adapter: process
      conformanceProofUri: local://examples/collector-extensions/pagerduty/testdata/fixtures/complete-result.json
      conformanceStatus: passed
      policyResult: missing_proof
    revocation:
      revoked: false
`

func newTestRegistrySubcommand(t *testing.T, args ...string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	leaf, _, err := newRegistryCommand().Find(args)
	if err != nil || leaf == nil {
		t.Fatalf("find registry %v: %v", args, err)
	}
	var stdout bytes.Buffer
	leaf.SetOut(&stdout)
	leaf.SetErr(&bytes.Buffer{})
	leaf.SetIn(strings.NewReader(""))
	return leaf, &stdout
}

func TestRegistryCommandsRegistered(t *testing.T) {
	lockCommandTree(t)
	for _, args := range [][]string{
		{"registry"},
		{"registry", "verify"},
		{"registry", "search"},
	} {
		cmd, _, err := rootCmd.Find(args)
		if err != nil || cmd == nil || cmd.Name() != args[len(args)-1] {
			t.Fatalf("command %v not registered (err=%v)", args, err)
		}
	}
}

func TestRegistryVerifyAndSearchCommands(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.yaml")
	if err := os.WriteFile(indexPath, []byte(testCLIRegistryIndexYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	verifyCmd, verifyOut := newTestRegistrySubcommand(t, "verify")
	setCmdFlags(t, verifyCmd, map[string]string{"json": "true"})
	if err := verifyCmd.RunE(verifyCmd, []string{indexPath}); err != nil {
		t.Fatalf("registry verify error = %v", err)
	}
	if !strings.Contains(verifyOut.String(), `"valid": true`) || !strings.Contains(verifyOut.String(), `"entry_count": 1`) {
		t.Fatalf("verifyOut = %q", verifyOut.String())
	}

	reservedPath := filepath.Join(dir, "reserved.yaml")
	reservedYAML := strings.Replace(testCLIRegistryIndexYAML, "dev.eshu.examples.pagerduty.incident", "attestation.statement", 1)
	if err := os.WriteFile(reservedPath, []byte(reservedYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	resVerifyCmd, resVerifyOut := newTestRegistrySubcommand(t, "verify")
	if err := resVerifyCmd.RunE(resVerifyCmd, []string{reservedPath}); err == nil {
		t.Fatal("expected error when registry verify sees core-owned fact kind")
	}
	if !strings.Contains(resVerifyOut.String(), "unsupported_fact_kind") {
		t.Fatalf("resVerifyOut = %q, want unsupported_fact_kind", resVerifyOut.String())
	}

	// Search over HTTP with query + filters.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testCLIRegistryIndexYAML))
	}))
	defer srv.Close()

	searchCmd, searchOut := newTestRegistrySubcommand(t, "search")
	setCmdFlags(t, searchCmd, map[string]string{
		"index":     srv.URL,
		"type":      "collector",
		"channel":   "experimental",
		"publisher": "eshu-hq",
	})
	if err := searchCmd.RunE(searchCmd, []string{"pagerduty"}); err != nil {
		t.Fatalf("registry search error = %v", err)
	}
	if !strings.Contains(searchOut.String(), "dev.eshu.examples.pagerduty") {
		t.Fatalf("searchOut = %q", searchOut.String())
	}

	// Search JSON output with no query arg.
	jsonCmd, jsonOut := newTestRegistrySubcommand(t, "search")
	setCmdFlags(t, jsonCmd, map[string]string{
		"index": indexPath,
		"json":  "true",
	})
	if err := jsonCmd.RunE(jsonCmd, nil); err != nil {
		t.Fatalf("registry search --json error = %v", err)
	}
	if !strings.Contains(jsonOut.String(), `"matched": 1`) {
		t.Fatalf("jsonOut = %q", jsonOut.String())
	}
}
