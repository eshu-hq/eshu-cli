// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpsetup

import (
	"strings"
	"testing"

	resultshape "github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestResultShapeDefaultsToDual pins the SDK resultshape behavior the CLI
// relies on: an unset value renders dual, structured is case-insensitive,
// unknown or padded values are rejected, and OrDual folds everything else to
// dual. This preserves the behavioral coverage the deleted
// internal/cli/resultshape copy pinned, now against the GA source of truth.
func TestResultShapeDefaultsToDual(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "dual", "Dual", "DUAL"} {
		got, err := resultshape.Parse(raw)
		if err != nil {
			t.Fatalf("Parse(%q) error = %v, want nil", raw, err)
		}
		if got != resultshape.Dual {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, resultshape.Dual)
		}
	}
	for _, raw := range []string{"structured", "Structured", "STRUCTURED"} {
		got, err := resultshape.Parse(raw)
		if err != nil {
			t.Fatalf("Parse(%q) error = %v, want nil", raw, err)
		}
		if got != resultshape.Structured {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, resultshape.Structured)
		}
	}
	for _, raw := range []string{"json", " dual", "dual ", "xml"} {
		got, err := resultshape.Parse(raw)
		if err == nil {
			t.Fatalf("Parse(%q) = %q, want error", raw, got)
		}
		if !strings.Contains(err.Error(), "dual") || !strings.Contains(err.Error(), "structured") {
			t.Fatalf("Parse(%q) error = %q, want both allowed modes (dual, structured) named", raw, err)
		}
	}
	for _, tc := range []struct {
		in   resultshape.Mode
		want resultshape.Mode
	}{
		{resultshape.Structured, resultshape.Structured},
		{resultshape.Dual, resultshape.Dual},
		{"", resultshape.Dual},
		{"yaml", resultshape.Dual},
	} {
		if got := resultshape.OrDual(tc.in); got != tc.want {
			t.Fatalf("OrDual(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
