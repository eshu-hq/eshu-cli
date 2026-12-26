// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package jsonwrite

import (
	"encoding/json"
	"io"
)

// Write serializes v as indented JSON with HTML escaping off: a path or URL
// in a response keeps its literal &, < and > instead of arriving as \u
// escapes an operator then has to decode. The envelope is indented two
// spaces, and Encode appends the trailing newline every caller has always
// emitted, so output piped between commands keeps its exact bytes.
//
// The encoder error is returned unwrapped: these bytes are the CLI's stable
// text output, and a failed write's error is the operator-facing text.
func Write(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v) //nolint:wrapcheck // operator-facing write error; a wrap would change printed text
}
