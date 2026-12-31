// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package apicontract_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract/rowvalue"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// TestSDKEnvelopeWireParity verifies that runtimecontract/querycontract and
// wirecontract produce byte-identical JSON wire envelopes and carry identical
// truth, freshness, profile, and error-code vocabularies after deduplicating
// local truth.go, freshness.go, and envelope.go.
func TestSDKEnvelopeWireParity(t *testing.T) {
	t.Parallel()

	qcEnv := querycontract.ResponseEnvelope{
		Data: map[string]any{"count": 2},
		Truth: &querycontract.TruthEnvelope{
			Level:      querycontract.TruthLevelPartial,
			Capability: "query.service_context",
			Profile:    querycontract.ProfileProduction,
			Basis:      querycontract.TruthBasisAuthoritativeGraph,
			Backend:    querycontract.GraphBackendNeo4j,
			Freshness: querycontract.TruthFreshness{
				State:      querycontract.FreshnessStale,
				ObservedAt: "2026-12-31T00:00:00Z",
				Detail:     "pending generation",
				Cause:      querycontract.FreshnessCausePendingRepoGeneration,
				NextCheck: &querycontract.FreshnessNextCheck{
					Tool:   "get_index_status",
					Route:  "GET /api/v0/status",
					Reason: "check repo generation progress",
					Params: map[string]string{"repo_id": "r1"},
				},
			},
			Reason:    "bounded read",
			Truncated: true,
			Omissions: []querycontract.TruthOmission{
				{Section: "dependencies", Detail: "handles", Total: 42},
			},
		},
		Error: &querycontract.ErrorEnvelope{
			Code:          querycontract.ErrorCodeUnsupportedCapability,
			Message:       "profile too low",
			Capability:    "query.service_context",
			CorrelationID: "corr-1",
			Profiles: &querycontract.ErrorProfiles{
				Current:  querycontract.ProfileLocalLightweight,
				Required: querycontract.ProfileLocalAuthoritative,
			},
			Details: map[string]any{"hint": "upgrade"},
		},
	}

	wcEnv := wirecontract.ResponseEnvelope{
		Data: map[string]any{"count": 2},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelPartial,
			Capability: "query.service_context",
			Profile:    wirecontract.ProfileProduction,
			Basis:      wirecontract.TruthBasisAuthoritativeGraph,
			Backend:    wirecontract.GraphBackendNeo4j,
			Freshness: wirecontract.TruthFreshness{
				State:      wirecontract.FreshnessStale,
				ObservedAt: "2026-12-31T00:00:00Z",
				Detail:     "pending generation",
				Cause:      wirecontract.FreshnessCausePendingRepoGeneration,
				NextCheck: &wirecontract.FreshnessNextCheck{
					Tool:   "get_index_status",
					Route:  "GET /api/v0/status",
					Reason: "check repo generation progress",
					Params: map[string]string{"repo_id": "r1"},
				},
			},
			Reason:    "bounded read",
			Truncated: true,
			Omissions: []wirecontract.TruthOmission{
				{Section: "dependencies", Detail: "handles", Total: 42},
			},
		},
		Error: &wirecontract.ErrorEnvelope{
			Code:          wirecontract.ErrorCodeUnsupportedCapability,
			Message:       "profile too low",
			Capability:    "query.service_context",
			CorrelationID: "corr-1",
			Profiles: &wirecontract.ErrorProfiles{
				Current:  wirecontract.ProfileLocalLightweight,
				Required: wirecontract.ProfileLocalAuthoritative,
			},
			Details: map[string]any{"hint": "upgrade"},
		},
	}

	qcBytes, err := json.Marshal(qcEnv)
	if err != nil {
		t.Fatalf("marshal querycontract envelope: %v", err)
	}
	wcBytes, err := json.Marshal(wcEnv)
	if err != nil {
		t.Fatalf("marshal wirecontract envelope: %v", err)
	}
	if string(qcBytes) != string(wcBytes) {
		t.Fatalf("wire parity drift:\nquerycontract: %s\nwirecontract:  %s", qcBytes, wcBytes)
	}
}

func TestSDKFreshnessCauseParity(t *testing.T) {
	t.Parallel()

	causes := []querycontract.FreshnessCause{
		querycontract.FreshnessCausePendingRepoGeneration,
		querycontract.FreshnessCauseReducerBacklog,
		querycontract.FreshnessCauseDeadLetteredDomain,
		querycontract.FreshnessCauseMissingCollectorCompletion,
		querycontract.FreshnessCauseContentCoverageUnavailable,
		querycontract.FreshnessCauseUnsupportedProfile,
		querycontract.FreshnessCauseRetentionExpired,
		querycontract.FreshnessCausePendingSearchVector,
	}
	for _, cause := range causes {
		if !querycontract.ValidFreshnessCause(cause) {
			t.Fatalf("querycontract.ValidFreshnessCause(%q) = false", cause)
		}
		if !wirecontract.ValidFreshnessCause(wirecontract.FreshnessCause(cause)) {
			t.Fatalf("wirecontract.ValidFreshnessCause(%q) = false", cause)
		}
		check, ok := querycontract.FreshnessCauseNextCheck(cause)
		if !ok {
			t.Fatalf("FreshnessCauseNextCheck(%q) missing", cause)
		}
		if check.Tool == "" && check.Route == "" {
			t.Fatalf("FreshnessCauseNextCheck(%q) has neither tool nor route", cause)
		}
		if check.Reason == "" {
			t.Fatalf("FreshnessCauseNextCheck(%q) has empty reason", cause)
		}
	}
	if querycontract.ValidFreshnessCause("made_up_cause") {
		t.Fatal("expected unknown cause to be invalid")
	}
}

func TestSDKRowValueParity(t *testing.T) {
	t.Parallel()

	if got := querycontract.StringVal(map[string]any{"n": int64(42)}, "n"); got != "42" {
		t.Fatalf("StringVal(int64) = %q, want 42", got)
	}
	if got := rowvalue.StringVal(map[string]any{"n": nil}, "n"); got != "" {
		t.Fatalf("StringVal(nil) = %q, want empty", got)
	}
	if got := querycontract.BoolVal(map[string]any{"b": true}, "b"); !got {
		t.Fatal("BoolVal(true) = false")
	}
	if got := rowvalue.BoolVal(map[string]any{"b": "true"}, "b"); got {
		t.Fatal("BoolVal(string) must not coerce")
	}
	if got := querycontract.IntVal(map[string]any{"c": float64(7.9)}, "c"); got != 7 {
		t.Fatalf("IntVal(7.9) = %d, want 7", got)
	}
	if got := rowvalue.IntVal(map[string]any{"c": int64(-3)}, "c"); got != -3 {
		t.Fatalf("IntVal(-3) = %d, want -3", got)
	}
	if got := querycontract.StringSliceVal(map[string]any{"l": []any{"a", 1, nil, "b"}}, "l"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("StringSliceVal = %#v, want [a b]", got)
	}
	if got := rowvalue.FloatVal(map[string]any{"f": float32(0.5)}, "f"); got != 0.5 {
		t.Fatalf("FloatVal(0.5) = %v, want 0.5", got)
	}
}
