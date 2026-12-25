// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package firstrunbench

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// EnvelopeError is the error object inside the canonical `{data, truth, error}`
// JSON envelope shared by demo and first-run commands.
type EnvelopeError struct {
	// Message is the human-readable failure cause.
	Message string `json:"message"`
}

// ReadEnvelope reads the envelope bytes from a file path or, when the path is
// empty, from the provided reader (stdin).
func ReadEnvelope(stdin io.Reader, path string) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read envelope from stdin: %w", err)
		}
		return raw, nil
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- operator-supplied local benchmark artifact path, not an HTTP request param
	if err != nil {
		return nil, fmt.Errorf("read envelope file %q: %w", path, err)
	}
	return raw, nil
}
