// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package apicontract

import (
	"reflect"
	"testing"
)

func TestEnvelopeParsersAndReasonHelpers(t *testing.T) {
	t.Parallel()

	backend, err := ParseGraphBackend("neo4j")
	if err != nil || backend != GraphBackendNeo4j {
		t.Fatalf("ParseGraphBackend(neo4j) = (%q, %v)", backend, err)
	}
	if _, err := ParseGraphBackend("unknown"); err == nil {
		t.Fatal("ParseGraphBackend(unknown) expected error")
	}

	profile, err := ParseQueryProfile("production")
	if err != nil || profile != ProfileProduction {
		t.Fatalf("ParseQueryProfile(production) = (%q, %v)", profile, err)
	}
	if _, err := ParseQueryProfile("unknown"); err == nil {
		t.Fatal("ParseQueryProfile(unknown) expected error")
	}
	if got := NormalizeQueryProfile(" production "); got != ProfileProduction {
		t.Fatalf("NormalizeQueryProfile(\" production \") = %q, want %q", got, ProfileProduction)
	}
	if got := NormalizeQueryProfile("invalid"); got != "" {
		t.Fatalf("NormalizeQueryProfile(invalid) = %q, want empty", got)
	}

	reasons := AppendReason(nil, "  ")
	reasons = AppendReason(reasons, " first ")
	reasons = AppendReason(reasons, "first")
	reasons = AppendReason(reasons, "second")
	if !reflect.DeepEqual(reasons, []string{"first", "second"}) {
		t.Fatalf("AppendReason = %#v", reasons)
	}

	if got := NonEmptyStrings(nil); got != nil {
		t.Fatalf("NonEmptyStrings(nil) = %#v", got)
	}
	if got := NonEmptyStrings([]string{" ", "a", " b "}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("NonEmptyStrings = %#v", got)
	}
}

func TestFreshnessCauseAndErrorRetryable(t *testing.T) {
	t.Parallel()

	if !ValidFreshnessCause(FreshnessCauseReducerBacklog) {
		t.Fatal("expected reducer_backlog to be valid")
	}
	if ValidFreshnessCause("made_up_cause") {
		t.Fatal("expected made_up_cause to be invalid")
	}

	var nilEnv *ErrorEnvelope
	if nilEnv.Retryable() {
		t.Fatal("nil ErrorEnvelope must not be retryable")
	}
	if (&ErrorEnvelope{Code: ErrorCodeBackendUnavailable}).Retryable() {
		t.Fatal("default ErrorEnvelope must not be retryable")
	}
	if !(&ErrorEnvelope{Code: ErrorCodeBackendUnavailable, retryable: true}).Retryable() {
		t.Fatal("transient ErrorEnvelope should report retryable")
	}
}

func TestMapAndSliceHelpers(t *testing.T) {
	t.Parallel()

	if MapValue(nil, "k") != nil || MapValue(map[string]any{"k": "v"}, "k") != nil || MapValue(map[string]any{"k": map[string]any{}}, "k") != nil || MapValue(map[string]any{"other": 1}, "k") != nil {
		t.Fatal("MapValue should return nil for missing, empty, or wrong-type values")
	}
	nested := map[string]any{"a": 1}
	if got := MapValue(map[string]any{"k": nested}, "k"); !reflect.DeepEqual(got, nested) {
		t.Fatalf("MapValue = %#v", got)
	}

	if UniqueSortedStrings(nil) != nil {
		t.Fatal("UniqueSortedStrings(nil) should be nil")
	}
	if got := UniqueSortedStrings([]string{" b ", "", "a", "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("UniqueSortedStrings = %#v", got)
	}

	orig := map[string]any{"k": "v"}
	copied := CopyMap(orig)
	copied["k"] = "changed"
	if orig["k"] != "v" {
		t.Fatal("CopyMap mutated original")
	}

	var list []string
	AppendUniqueString(&list, " ")
	AppendUniqueString(&list, "one")
	AppendUniqueString(&list, "one")
	AppendUniqueString(&list, " two ")
	if !reflect.DeepEqual(list, []string{"one", "two"}) {
		t.Fatalf("AppendUniqueString = %#v", list)
	}

	if MapSliceValue(nil, "k") != nil || MapSliceValue(map[string]any{"x": 1}, "k") != nil || MapSliceValue(map[string]any{"k": "bad"}, "k") != nil {
		t.Fatal("MapSliceValue should return nil for missing or invalid")
	}
	typedMaps := []map[string]any{{"id": 1}}
	if got := MapSliceValue(map[string]any{"k": typedMaps}, "k"); !reflect.DeepEqual(got, typedMaps) {
		t.Fatalf("MapSliceValue([]map) = %#v", got)
	}
	if got := MapSliceValue(map[string]any{"k": []any{map[string]any{"id": 2}, "skip"}}, "k"); len(got) != 1 || got[0]["id"] != 2 {
		t.Fatalf("MapSliceValue([]any) = %#v", got)
	}

	if got := FirstNonEmptyString("", "  ", " hit ", "later"); got != "hit" {
		t.Fatalf("FirstNonEmptyString = %q", got)
	}
	if got := FirstNonEmptyString("", " "); got != "" {
		t.Fatalf("FirstNonEmptyString(empty) = %q", got)
	}
	if CleanMetadataString(" <nil> ") != "" || CleanMetadataString(" ") != "" || CleanMetadataString(" ok ") != "ok" {
		t.Fatal("CleanMetadataString mismatch")
	}

	if StringSliceValue(nil, "k") != nil || StringSliceValue(map[string]any{"x": 1}, "k") != nil || StringSliceValue(map[string]any{"k": 123}, "k") != nil {
		t.Fatal("StringSliceValue invalid cases should be nil")
	}
	if got := StringSliceValue(map[string]any{"k": []string{" a ", ""}}, "k"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("StringSliceValue([]string) = %#v", got)
	}
	if got := StringSliceValue(map[string]any{"k": []any{" a ", 42, ""}}, "k"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("StringSliceValue([]any) = %#v", got)
	}

	if MaxInt(3, 1) != 3 || MaxInt(1, 5) != 5 {
		t.Fatal("MaxInt mismatch")
	}
	if MetadataString(map[string]any{"a": "yes", "b": 42}, "a") != "yes" ||
		MetadataString(map[string]any{"a": "yes", "b": 42}, "b") != "" ||
		MetadataString(map[string]any{"a": "yes"}, "missing") != "" {
		t.Fatal("MetadataString mismatch")
	}
}
