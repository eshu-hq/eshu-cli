// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package playbook

import (
	"testing"

	querycontract "github.com/eshu-hq/eshu-cli/internal/apicontract"
)

func TestSupportReturnsIndependentExactCeilings(t *testing.T) {
	t.Parallel()

	s := Support()
	if s.RequiredProfile != querycontract.ProfileLocalLightweight {
		t.Fatalf("RequiredProfile = %q, want %q", s.RequiredProfile, querycontract.ProfileLocalLightweight)
	}
	for name, ptr := range map[string]*querycontract.TruthLevel{
		"LocalLightweightMax":   s.LocalLightweightMax,
		"LocalAuthoritativeMax": s.LocalAuthoritativeMax,
		"LocalFullStackMax":     s.LocalFullStackMax,
		"ProductionMax":         s.ProductionMax,
	} {
		if ptr == nil || *ptr != querycontract.TruthLevelExact {
			t.Fatalf("%s = %v, want exact", name, ptr)
		}
	}
	*s.LocalLightweightMax = querycontract.TruthLevelFallback
	if *s.ProductionMax != querycontract.TruthLevelExact {
		t.Fatal("Support ceilings share a backing pointer")
	}
}

func TestLookupUnknownReturnsFalse(t *testing.T) {
	t.Parallel()

	if _, ok := Lookup("does-not-exist"); ok {
		t.Fatal("Lookup(does-not-exist) = true, want false")
	}
	catalog := Catalog()
	if _, ok := Lookup(catalog[0].ID); !ok {
		t.Fatalf("Lookup(%q) = false, want true", catalog[0].ID)
	}
}

func TestValidateRejectsMalformedDefinitions(t *testing.T) {
	t.Parallel()

	valid := Catalog()[0]

	cases := []struct {
		name   string
		mutate func(*Definition)
	}{
		{"empty_id", func(d *Definition) { d.ID = "" }},
		{"empty_name", func(d *Definition) { d.Name = "" }},
		{"empty_version", func(d *Definition) { d.Version = "" }},
		{"empty_prompt_family", func(d *Definition) { d.PromptFamily = "" }},
		{"no_steps", func(d *Definition) { d.Steps = nil }},
		{"no_failure_modes", func(d *Definition) { d.FailureModes = nil }},
		{"empty_input_name", func(d *Definition) { d.RequiredInputs = []Input{{Name: "", Type: InputString}} }},
		{"unknown_input_type", func(d *Definition) { d.RequiredInputs = []Input{{Name: "x", Type: "bogus"}} }},
		{"duplicate_input", func(d *Definition) {
			d.RequiredInputs = []Input{{Name: "x", Type: InputString}, {Name: "x", Type: InputString}}
		}},
		{"raw_cypher_tool", func(d *Definition) {
			s := d.Steps[0]
			s.Tool = "execute_cypher_query"
			d.Steps = []Step{s}
		}},
		{"duplicate_step_id", func(d *Definition) {
			d.Steps = []Step{d.Steps[0], d.Steps[0]}
		}},
		{"blank_failure_mode", func(d *Definition) {
			d.FailureModes = []FailureMode{{Condition: "c", Meaning: "", Fallback: "f"}}
		}},
		{"unknown_truth_class", func(d *Definition) {
			s := d.Steps[0]
			s.ExpectedTruth = "not_a_truth_class"
			d.Steps = []Step{s}
		}},
		{"empty_step_id", func(d *Definition) {
			s := d.Steps[0]
			s.ID = ""
			d.Steps = []Step{s}
		}},
		{"empty_step_tool", func(d *Definition) {
			s := d.Steps[0]
			s.Tool = ""
			d.Steps = []Step{s}
		}},
		{"empty_step_evidence", func(d *Definition) {
			s := d.Steps[0]
			s.EvidenceExpected = ""
			d.Steps = []Step{s}
		}},
		{"empty_drilldown_tool", func(d *Definition) {
			s := d.Steps[0]
			s.Drilldowns = []Drilldown{{Tool: ""}}
			d.Steps = []Step{s}
		}},
		{"raw_cypher_drilldown", func(d *Definition) {
			s := d.Steps[0]
			s.Drilldowns = []Drilldown{{Tool: "execute_cypher_query"}}
			d.Steps = []Step{s}
		}},
		{"undeclared_input_param", func(d *Definition) {
			s := d.Steps[0]
			s.Params = []Param{InputParam("k", "undeclared")}
			d.Steps = []Step{s}
		}},
		{"duplicate_param", func(d *Definition) {
			s := d.Steps[0]
			s.Params = []Param{ConstStringParam("k", "a"), ConstStringParam("k", "b")}
			d.Steps = []Step{s}
		}},
		{"multiple_source_param", func(d *Definition) {
			s := d.Steps[0]
			s.Params = []Param{{Name: "both", FromInput: "x", ConstString: "y"}}
			d.Steps = []Step{s}
		}},
		{"multiple_source_int_bool", func(d *Definition) {
			s := d.Steps[0]
			p := LimitParam("limit", 10)
			p.hasConstBool = true
			s.Params = []Param{p}
			d.Steps = []Step{s}
		}},
		{"empty_param_name", func(d *Definition) {
			s := d.Steps[0]
			s.Params = []Param{ConstStringParam("", "x")}
			d.Steps = []Step{s}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := valid
			d.RequiredInputs = append([]Input(nil), valid.RequiredInputs...)
			d.Steps = append([]Step(nil), valid.Steps...)
			d.FailureModes = append([]FailureMode(nil), valid.FailureModes...)
			tc.mutate(&d)
			if err := d.Validate(); err == nil {
				t.Fatalf("Validate() for %s returned nil, want error", tc.name)
			}
		})
	}
}
