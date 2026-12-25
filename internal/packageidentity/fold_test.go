// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package packageidentity

import "testing"

func TestLowerASCII(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"already-lower-123", "already-lower-123"},
		{"React-DOM", "react-dom"},
		{"@Babel/Core", "@babel/core"},
		{"Ser\u0130log", "ser\u0130log"},
		{"\u212Aelvin", "\u212Aelvin"},
	}
	for _, tc := range cases {
		if got := LowerASCII(tc.in); got != tc.want {
			t.Errorf("LowerASCII(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
