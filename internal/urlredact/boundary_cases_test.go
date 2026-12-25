// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package urlredact

import "testing"

func TestBoundaryCasesMatchFreeTextWalk(t *testing.T) {
	t.Parallel()

	cases := BoundaryCases()
	if len(cases) == 0 {
		t.Fatal("BoundaryCases() returned empty slice")
	}
	provesCount := 0
	for _, tc := range cases {
		if tc.ProvesRemoval() {
			provesCount++
		}
		gotFree, _ := FreeText(tc.Input, nil)
		if err := tc.CheckFreeTextSecret(gotFree); err != nil {
			t.Errorf("%s: %v", tc.Name, err)
		}
		if err := tc.CheckEndpointSecret(tc.WantEndpoint); err != nil {
			t.Errorf("%s WantEndpoint: %v", tc.Name, err)
		}
	}
	if provesCount == 0 {
		t.Fatal("expected at least one BoundaryCase where ProvesRemoval() is true")
	}
}
