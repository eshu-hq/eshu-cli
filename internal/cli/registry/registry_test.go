// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdkregistry "github.com/eshu-hq/eshu-sdk/registry"
)

const validRegistryIndexYAML = `apiVersion: eshu.dev/community-extension-index/v1alpha1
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
  - componentId: dev.acme.rulepack.cloud
    publisher: acme
    version: 1.2.0
    lifecycleChannel: verified
    installable: true
    manifestDigest: sha256:931054e589cd0426749be92cd988bb53ebce4832593eb4c19049275987025621
    artifacts:
      - image: ghcr.io/acme/cloud-pack@sha256:5dc5d23fe8399f3593fbaccd2782764321b80e49aee2001619943c3a5f7c2877
    compatibleCore: ">=0.1.0 <0.2.0"
    componentType: rule-pack
    consumedFacts:
      - kind: dev.acme.cloud.instance
        schemaVersions: ["1.0.0"]
    emittedGraph:
      nodes: ["CloudInstance"]
      edges: ["RUNS_IN"]
    telemetry:
      metricsPrefix: acme_cloud_pack_
    source:
      repository: https://github.com/acme/cloud-pack
    review:
      pr: https://github.com/eshu-hq/eshu/pull/999
    provenance:
      required: true
      mode: sigstore
      signature: sigstore:sha256:5dc5d23fe8399f3593fbaccd2782764321b80e49aee2001619943c3a5f7c2877
    conformance:
      schemaVersion: correlation-dsl
      status: passed
      proofUri: https://github.com/acme/cloud-pack/actions/runs/1
    publication:
      status: published
    compatibilityBadge:
      manifestApiVersion: eshu.dev/v1alpha1
      manifestDigest: sha256:931054e589cd0426749be92cd988bb53ebce4832593eb4c19049275987025621
      compatibleCore: ">=0.1.0 <0.2.0"
      artifactDigest: sha256:5dc5d23fe8399f3593fbaccd2782764321b80e49aee2001619943c3a5f7c2877
      signatureStatus: signed
      provenanceStatus: verified
      runtimeProtocol: correlation-pack/v1
      adapter: rule-pack
      conformanceProofUri: https://github.com/acme/cloud-pack/actions/runs/1
      conformanceStatus: passed
      policyResult: installable
    revocation:
      revoked: false
`

const invalidRegistryIndexYAML = `apiVersion: eshu.dev/community-extension-index/v1alpha1
kind: CommunityExtensionIndex
entries:
  - componentId: dev.acme.bad
    publisher: ""
    version: ""
`

func writeTempIndex(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyValidAndInvalid(t *testing.T) {
	t.Parallel()

	validPath := writeTempIndex(t, "valid.yaml", validRegistryIndexYAML)
	var textOut, jsonOut bytes.Buffer
	if err := RunVerify(&textOut, false, validPath); err != nil {
		t.Fatalf("RunVerify(valid text) error = %v", err)
	}
	if !strings.Contains(textOut.String(), "verified registry index (2 entries)") {
		t.Fatalf("textOut = %q", textOut.String())
	}
	if err := RunVerify(&jsonOut, true, validPath); err != nil {
		t.Fatalf("RunVerify(valid json) error = %v", err)
	}
	var decoded VerifyResult
	if err := json.Unmarshal(jsonOut.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Valid || decoded.EntryCount != 2 || len(decoded.Issues) != 0 {
		t.Fatalf("decoded = %+v", decoded)
	}

	invalidPath := writeTempIndex(t, "invalid.yaml", invalidRegistryIndexYAML)
	var badText, badJSON bytes.Buffer
	if err := RunVerify(&badText, false, invalidPath); err == nil {
		t.Fatal("expected error for invalid index")
	}
	if !strings.Contains(badText.String(), "verification failed") || !strings.Contains(badText.String(), "missing_metadata") {
		t.Fatalf("badText = %q", badText.String())
	}
	if err := RunVerify(&badJSON, true, invalidPath); err == nil {
		t.Fatal("expected error for invalid index JSON")
	}
	var badDecoded VerifyResult
	if err := json.Unmarshal(badJSON.Bytes(), &badDecoded); err != nil {
		t.Fatal(err)
	}
	if badDecoded.Valid || badDecoded.EntryCount != 1 || len(badDecoded.Issues) == 0 {
		t.Fatalf("badDecoded = %+v", badDecoded)
	}
	if badDecoded.Issues[0].Path == "" || badDecoded.Issues[0].Code == "" || badDecoded.Issues[0].Message == "" {
		t.Fatalf("structured issue missing fields: %+v", badDecoded.Issues[0])
	}
}

func TestVerifyErrors(t *testing.T) {
	t.Parallel()

	if _, err := VerifyFile(""); err == nil {
		t.Fatal("expected error for empty path")
	}
	missingDir := t.TempDir()
	missingPath := filepath.Join(missingDir, "missing.yaml")
	if _, err := VerifyFile(missingPath); err == nil {
		t.Fatal("expected error for missing file")
	} else {
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing file err = %v, want os.ErrNotExist", err)
		}
		if strings.Contains(err.Error(), missingDir) || strings.Contains(err.Error(), "missing.yaml") {
			t.Fatalf("missing file err leaked local path: %v", err)
		}
	}
	if _, err := VerifyFile(missingDir); err == nil {
		t.Fatal("expected error reading directory as index")
	} else if strings.Contains(err.Error(), missingDir) {
		t.Fatalf("directory read err leaked local path: %v", err)
	}
	if _, err := VerifyBytes([]byte("   ")); err == nil {
		t.Fatal("expected error for empty document")
	}
	oversized := writeTempIndex(t, "big.yaml", strings.Repeat("a", sdkregistry.MaxIndexBytes+10))
	if _, err := VerifyFile(oversized); err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
		t.Fatalf("oversized err = %v", err)
	} else if strings.Contains(err.Error(), filepath.Dir(oversized)) {
		t.Fatalf("oversized err leaked local path: %v", err)
	}
}

func TestVerifyRejectsCoreOwnedFactKinds(t *testing.T) {
	t.Parallel()

	for _, coreKind := range []string{"ci.artifact", "attestation.statement"} {
		t.Run(coreKind, func(t *testing.T) {
			t.Parallel()
			raw := strings.Replace(validRegistryIndexYAML, "dev.eshu.examples.pagerduty.incident", coreKind, 1)
			res, err := VerifyBytes([]byte(raw))
			if err == nil {
				t.Fatalf("VerifyBytes(%s) succeeded, want error", coreKind)
			}
			if res.Valid {
				t.Fatalf("VerifyBytes(%s) reported Valid=true", coreKind)
			}
			found := false
			for _, issue := range res.Issues {
				if issue.Code == sdkregistry.IssueUnsupportedFactKind {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("VerifyBytes(%s) issues = %+v, want %s", coreKind, res.Issues, sdkregistry.IssueUnsupportedFactKind)
			}
		})
	}

	if isCoreFactKind("") || isCoreFactKind("dev.eshu.examples.pagerduty.incident") {
		t.Fatal("unexpected true from isCoreFactKind for empty/custom kind")
	}
	if !isCoreFactKind("ci.artifact") || !isCoreFactKind("attestation.statement") {
		t.Fatal("expected core fact kinds to be reserved")
	}
	if _, err := parseReservedFactKinds([]byte(":::bad")); err == nil {
		t.Fatal("expected error for malformed YAML")
	}
	if _, err := parseReservedFactKinds([]byte("families: {}\n")); err == nil {
		t.Fatal("expected error for empty families")
	}
}

func TestVerifyFirstPartyAcceptsCoreAndSharedKindsAndRejectsNonFirstParty(t *testing.T) {
	t.Parallel()

	const firstPartyIndexYAML = `apiVersion: eshu.dev/community-extension-index/v1alpha1
kind: CommunityExtensionIndex
entries:
  - componentId: dev.eshu.collector.aws-cloud
    publisher: eshu-hq
    version: 0.3.2
    lifecycleChannel: first-party
    installable: true
    manifestDigest: sha256:231c9e6888cb0000000000000000000000000000000000000000000000000001
    artifacts:
      - image: ghcr.io/eshu-hq/eshu-collector-aws-cloud@sha256:d0ba4e256de2aa89aa265cb8457f1e609d046097ef46f7be0c396793936dd8ee
    compatibleCore: ">=0.1.1 <0.2.0"
    componentType: collector
    collectorKinds: [aws]
    emittedFacts:
      - kind: aws_resource
        schemaVersions: [1.0.0]
        sourceConfidence: [reported]
      - kind: observability.source_instance
        schemaVersions: [1.0.0]
        sourceConfidence: [reported]
    consumerContracts:
      reducer:
        phases: [aws_cloud_runtime_drift]
    telemetry:
      metricsPrefix: eshu_dp_aws_cloud_collector_
    source:
      repository: https://github.com/eshu-hq/eshu-collector-aws-cloud
    review:
      pr: https://github.com/eshu-hq/eshu/issues/13818
    provenance:
      required: true
      mode: sigstore
      signature: sigstore:sha256:d0ba4e256de2aa89aa265cb8457f1e609d046097ef46f7be0c396793936dd8ee
    conformance:
      schemaVersion: eshu.extension.conformance.v1
      status: passed
      proofUri: https://github.com/eshu-hq/eshu-collector-aws-cloud/tree/v0.3.2
    publication:
      status: published
    compatibilityBadge:
      manifestApiVersion: eshu.dev/v1alpha1
      manifestDigest: sha256:231c9e6888cb0000000000000000000000000000000000000000000000000001
      compatibleCore: ">=0.1.1 <0.2.0"
      artifactDigest: sha256:d0ba4e256de2aa89aa265cb8457f1e609d046097ef46f7be0c396793936dd8ee
      signatureStatus: signed
      provenanceStatus: verified
      runtimeProtocol: collector-sdk/v1alpha3
      adapter: process
      conformanceProofUri: https://github.com/eshu-hq/eshu-collector-aws-cloud/tree/v0.3.2
      conformanceStatus: passed
      policyResult: installable
    revocation:
      revoked: false
  - componentId: dev.eshu.collector.grafana
    publisher: eshu-hq
    version: 0.2.1
    lifecycleChannel: first-party
    installable: true
    manifestDigest: sha256:f0db2fa3ec0d0000000000000000000000000000000000000000000000000002
    artifacts:
      - image: ghcr.io/eshu-hq/eshu-collector-grafana@sha256:9c50b7311cf80b25ce68b9cf623f8e630d03d73c9dcdbec7cd4fe4d0a7fa3c27
    compatibleCore: ">=0.1.1 <0.2.0"
    componentType: collector
    collectorKinds: [grafana]
    emittedFacts:
      - kind: observability.source_instance
        schemaVersions: [1.0.0]
        sourceConfidence: [reported]
    consumerContracts:
      reducer:
        phases: [observability_coverage_correlation]
    telemetry:
      metricsPrefix: eshu_dp_grafana_
    source:
      repository: https://github.com/eshu-hq/eshu-collector-grafana
    review:
      pr: https://github.com/eshu-hq/eshu/issues/13818
    provenance:
      required: true
      mode: sigstore
      signature: sigstore:sha256:9c50b7311cf80b25ce68b9cf623f8e630d03d73c9dcdbec7cd4fe4d0a7fa3c27
    conformance:
      schemaVersion: eshu.extension.conformance.v1
      status: passed
      proofUri: https://github.com/eshu-hq/eshu-collector-grafana/tree/v0.2.1
    publication:
      status: published
    compatibilityBadge:
      manifestApiVersion: eshu.dev/v1alpha1
      manifestDigest: sha256:f0db2fa3ec0d0000000000000000000000000000000000000000000000000002
      compatibleCore: ">=0.1.1 <0.2.0"
      artifactDigest: sha256:9c50b7311cf80b25ce68b9cf623f8e630d03d73c9dcdbec7cd4fe4d0a7fa3c27
      signatureStatus: signed
      provenanceStatus: verified
      runtimeProtocol: collector-sdk/v1alpha1
      adapter: process
      conformanceProofUri: https://github.com/eshu-hq/eshu-collector-grafana/tree/v0.2.1
      conformanceStatus: passed
      policyResult: installable
    revocation:
      revoked: false
`

	// Positive: eshu-hq first-party entries with undotted + shared core fact kinds pass.
	res, err := VerifyBytes([]byte(firstPartyIndexYAML))
	if err != nil || !res.Valid || res.EntryCount != 2 {
		t.Fatalf("VerifyBytes(first-party) = (%+v, %v), want valid with 2 entries", res, err)
	}
	path := writeTempIndex(t, "first-party.yaml", firstPartyIndexYAML)
	var out bytes.Buffer
	if err := RunVerify(&out, false, path); err != nil {
		t.Fatalf("RunVerify(first-party) error = %v", err)
	}

	// Negative 1: non-eshu-hq publisher cannot claim first-party channel or core kinds.
	spoofed := strings.Replace(firstPartyIndexYAML, "publisher: eshu-hq", "publisher: acme", 1)
	res, err = VerifyBytes([]byte(spoofed))
	if err == nil || res.Valid {
		t.Fatalf("VerifyBytes(non-eshu-hq first-party) = (%+v, %v), want error", res, err)
	}
	var gotChannel, gotKind bool
	for _, iss := range res.Issues {
		if iss.Code == sdkregistry.IssueUnsupportedChannel {
			gotChannel = true
		}
		if iss.Code == sdkregistry.IssueUnsupportedFactKind {
			gotKind = true
		}
	}
	if !gotChannel || !gotKind {
		t.Fatalf("non-eshu-hq first-party issues = %+v, want both unsupported_channel and unsupported_fact_kind", res.Issues)
	}

	// Negative 2: non-first-party eshu-hq entry still fails closed on core-owned fact kinds.
	nonFP := strings.Replace(firstPartyIndexYAML, "lifecycleChannel: first-party", "lifecycleChannel: community-maintained", 1)
	res, err = VerifyBytes([]byte(nonFP))
	if err == nil || res.Valid {
		t.Fatalf("VerifyBytes(non-first-party core kind) = (%+v, %v), want error", res, err)
	}
	foundKind := false
	for _, iss := range res.Issues {
		if iss.Code == sdkregistry.IssueUnsupportedFactKind {
			foundKind = true
			break
		}
	}
	if !foundKind {
		t.Fatalf("non-first-party core kind issues = %+v, want unsupported_fact_kind", res.Issues)
	}
}

func TestSearchLocalAndFilters(t *testing.T) {
	t.Parallel()

	indexPath := writeTempIndex(t, "index.yaml", validRegistryIndexYAML)

	// Unfiltered search returns sorted entries (acme before eshu).
	res, err := Search(context.Background(), SearchOptions{IndexSource: indexPath})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if res.Total != 2 || res.Matched != 2 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if res.Entries[0].ComponentID != "dev.acme.rulepack.cloud" || res.Entries[1].ComponentID != "dev.eshu.examples.pagerduty" {
		t.Fatalf("entries not deterministically sorted: %+v", res.Entries)
	}

	// Filter by --type rule_pack (underscore alias for rule-pack).
	rpRes, err := Search(context.Background(), SearchOptions{
		IndexSource: indexPath,
		Type:        "rule_pack",
	})
	if err != nil || rpRes.Matched != 1 || rpRes.Entries[0].ComponentID != "dev.acme.rulepack.cloud" {
		t.Fatalf("rule_pack filter = (%+v, %v)", rpRes, err)
	}

	// Filter by query matching emitted fact kind + channel + publisher.
	qRes, err := Search(context.Background(), SearchOptions{
		IndexSource: indexPath,
		Query:       "incident",
		Type:        "collector",
		Channel:     "experimental",
		Publisher:   "eshu-hq",
	})
	if err != nil || qRes.Matched != 1 || qRes.Entries[0].ComponentID != "dev.eshu.examples.pagerduty" {
		t.Fatalf("filtered search = (%+v, %v)", qRes, err)
	}

	// Zero matches render cleanly.
	noneRes, err := Search(context.Background(), SearchOptions{
		IndexSource: indexPath,
		Query:       "nonexistent-xyz",
	})
	if err != nil || noneRes.Matched != 0 || noneRes.Entries == nil {
		t.Fatalf("zero match search = (%+v, %v)", noneRes, err)
	}

	var tableBuf, emptyBuf, jsonBuf bytes.Buffer
	if err := RenderSearch(&tableBuf, false, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tableBuf.String(), "COMPONENT_ID") || !strings.Contains(tableBuf.String(), "dev.acme.rulepack.cloud") {
		t.Fatalf("tableBuf = %q", tableBuf.String())
	}
	if err := RenderSearch(&emptyBuf, false, noneRes); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(emptyBuf.String(), "No matching registry entries found.") {
		t.Fatalf("emptyBuf = %q", emptyBuf.String())
	}
	if err := RenderSearch(&jsonBuf, true, noneRes); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jsonBuf.String(), `"entries": []`) {
		t.Fatalf("jsonBuf = %q", jsonBuf.String())
	}
}

func TestSearchHTTPAndEnvFallback(t *testing.T) {
	var gotTraceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		switch r.URL.Path {
		case "/index.yaml":
			_, _ = w.Write([]byte(validRegistryIndexYAML))
		case "/oversized.yaml":
			_, _ = w.Write(bytes.Repeat([]byte("x"), sdkregistry.MaxIndexBytes+64))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("TRACEPARENT", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	t.Setenv(IndexEnvVar, srv.URL+"/index.yaml")

	res, err := Search(context.Background(), SearchOptions{Query: "cloud"})
	if err != nil {
		t.Fatalf("HTTP Search() error = %v", err)
	}
	if res.Matched != 1 || res.Entries[0].ComponentID != "dev.acme.rulepack.cloud" {
		t.Fatalf("HTTP Search() = %+v", res)
	}
	if gotTraceparent == "" {
		t.Fatal("expected W3C traceparent header on HTTP registry fetch")
	}

	// Non-200 status errors cleanly.
	if _, err := Search(context.Background(), SearchOptions{IndexSource: srv.URL + "/missing"}); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("404 err = %v", err)
	}

	// Oversized HTTP response fails closed.
	if _, err := Search(context.Background(), SearchOptions{IndexSource: srv.URL + "/oversized.yaml"}); err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
		t.Fatalf("oversized HTTP err = %v", err)
	}

	// Invalid type errors cleanly.
	if _, err := Search(context.Background(), SearchOptions{IndexSource: srv.URL + "/index.yaml", Type: "plugin"}); err == nil {
		t.Fatal("expected error for unsupported type")
	}

	// Reducer type is accepted cleanly (returns 0 matches on this index).
	redRes, err := Search(context.Background(), SearchOptions{IndexSource: srv.URL + "/index.yaml", Type: "reducer"})
	if err != nil || redRes.Matched != 0 {
		t.Fatalf("reducer type search = (%+v, %v)", redRes, err)
	}

	// Missing both --index and env var errors cleanly.
	t.Setenv(IndexEnvVar, "")
	if _, err := Search(context.Background(), SearchOptions{}); err == nil || !strings.Contains(err.Error(), IndexEnvVar) {
		t.Fatalf("missing source err = %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestSearchRedactsURLErrorCredentials(t *testing.T) {
	t.Parallel()

	rawURL := "http://user:pw-secret@127.0.0.1:1/index.yaml?token=qs-secret-123"
	sentinel := errors.New("upstream transport failure")
	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, sentinel
		}),
	}
	_, err := Search(context.Background(), SearchOptions{
		IndexSource: rawURL,
		HTTPClient:  client,
	})
	if err == nil {
		t.Fatal("expected error from failing HTTP transport")
	}
	for _, forbidden := range []string{"user", "pw-secret", "qs-secret-123"} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("HTTP error leaked %q: %v", forbidden, err)
		}
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("HTTP error broke sentinel unwrap chain: %v", err)
	}
	var ue *url.Error
	if !errors.As(err, &ue) {
		t.Fatalf("HTTP error should retain sanitized *url.Error: %v", err)
	}

	// Request construction errors (invalid control char in URL) also redact.
	badURL := "http://user:pw-secret@127.0.0.1:1/index\x7f.yaml?token=qs-secret-123"
	_, reqErr := Search(context.Background(), SearchOptions{IndexSource: badURL})
	if reqErr == nil {
		t.Fatal("expected error for malformed request URL")
	}
	for _, forbidden := range []string{"user", "pw-secret", "qs-secret-123"} {
		if strings.Contains(reqErr.Error(), forbidden) {
			t.Fatalf("request build error leaked %q: %v", forbidden, reqErr)
		}
	}

	// Non-*url.Error cause containing a raw URL is also scrubbed while preserving unwrap.
	inner := errors.New("failed against " + rawURL)
	sanitized := sanitizeURLError(inner, rawURL, "http://redacted@127.0.0.1:1/index.yaml?token=redacted")
	if !errors.Is(sanitized, inner) {
		t.Fatalf("sanitized non-url error lost unwrap chain")
	}
	for _, forbidden := range []string{"user", "pw-secret", "qs-secret-123"} {
		if strings.Contains(sanitized.Error(), forbidden) {
			t.Fatalf("sanitized non-url error leaked %q: %v", forbidden, sanitized)
		}
	}
}
