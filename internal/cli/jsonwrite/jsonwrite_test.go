// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package jsonwrite_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
)

// TestWriteKeepsExactEnvelopeBytes pins the contract all six callers relied
// on: two-space indent, literal HTML characters, and one trailing newline.
func TestWriteKeepsExactEnvelopeBytes(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := jsonwrite.Write(&buf, map[string]any{"url": "https://h/x?a=1&b=<c>"}); err != nil {
		t.Fatalf("Write = %v, want nil", err)
	}
	got := buf.String()
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Fatalf("Write output %q has no single trailing newline", got)
	}
	if strings.Contains(got, `\u0026`) || strings.Contains(got, `\u003c`) {
		t.Fatalf("Write output %q escapes HTML, want literal &<>", got)
	}
	if !strings.Contains(got, "\n  \"url\"") {
		t.Fatalf("Write output %q is not two-space indented", got)
	}
}

type failWriter struct{ err error }

func (w failWriter) Write([]byte) (int, error) { return 0, w.err }

// TestWritePropagatesWriterErrors pins that a broken writer surfaces its own
// error unwrapped, the way every caller's stable text output always has.
func TestWritePropagatesWriterErrors(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	if err := jsonwrite.Write(failWriter{err: wantErr}, map[string]any{"a": 1}); err != wantErr {
		t.Fatalf("Write(failWriter) = %v, want %v", err, wantErr)
	}
}
