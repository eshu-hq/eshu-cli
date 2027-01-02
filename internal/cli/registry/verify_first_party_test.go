// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"bytes"
	"strings"
	"testing"

	sdkregistry "github.com/eshu-hq/eshu-sdk/registry"
)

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
