// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package competitiveparity

import (
	"strings"
	"testing"
)

func TestRenderMarkdownAndQualitySignalsCoverFailurePaths(t *testing.T) {
	t.Parallel()

	inv := Inventory{
		Docs: map[string]string{
			"docs/a.md": "contains alpha",
		},
	}
	expectations := []Expectation{{
		ID:           "demo_surface",
		DisplayName:  "Demo surface",
		PeerBaseline: "Peer baseline",
		Commands:     []string{" ", "demo"},
		Exercises:    []string{" ", "missing_exercise"},
		Docs: []DocExpectation{{
			Path: "docs/a.md",
		}},
		Quality: []QualityExpectation{{
			Dimension:   QualityDimensionActionability,
			DisplayName: "Actionability",
			Signals: []QualitySignal{
				{SourcePath: "docs/a.md", Term: "alpha"},
				{SourcePath: "", Term: "alpha"},
				{SourcePath: "", Term: "   "},
				{SourcePath: "", Term: "missing_global"},
				{SourcePath: "docs/a.md", Term: "missing_scoped"},
			},
		}},
		RelatedIssues:  []IssueRef{{Number: 100, Reason: "related"}},
		ResidualIssues: []IssueRef{{Number: 200, Reason: "residual"}},
	}}

	report := Validate(inv, expectations)
	if report.Pass {
		t.Fatal("expected failing report")
	}
	md := RenderMarkdown(report)
	for _, want := range []string{
		"- Status: **FAILED**",
		"## Demo surface (fail)",
		"- Presence: fail",
		"- Quality: fail",
		"- Related issues: #100 (related)",
		"- Residual issues: #200 (residual)",
		"`missing_global`",
		"`missing_scoped` in `docs/a.md`",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}
