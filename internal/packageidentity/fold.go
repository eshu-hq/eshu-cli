// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package packageidentity

import "strings"

// LowerASCII returns value with only the ASCII letters A-Z mapped to a-z. Every
// other byte, including each byte of a non-ASCII letter, is kept as written.
//
// Package identity folds case with this function, never with strings.ToLower:
// Unicode case mapping lowers U+0130 (capital I with dot above) to "i" and
// U+212A (Kelvin sign) to "k", which would give a lookalike name such as
// "Ser\u0130log" the key of the real "Serilog" package (#9584).
func LowerASCII(value string) string {
	first := -1
	for i := 0; i < len(value); i++ {
		if c := value[i]; 'A' <= c && c <= 'Z' {
			first = i
			break
		}
	}
	if first < 0 {
		return value
	}
	var lowered strings.Builder
	lowered.Grow(len(value))
	lowered.WriteString(value[:first])
	for i := first; i < len(value); i++ {
		c := value[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		lowered.WriteByte(c)
	}
	return lowered.String()
}
