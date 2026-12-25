// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package firstrunbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestMarker(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status CriterionStatus
		want   string
	}{
		{CriterionPass, "[ok]"},
		{CriterionFail, "[!!]"},
		{CriterionNotMeasured, "[--]"},
		{CriterionStatus("unknown"), "[--]"},
	}
	for _, tc := range cases {
		if got := Marker(tc.status); got != tc.want {
			t.Errorf("Marker(%q) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestReadEnvelope(t *testing.T) {
	t.Parallel()

	got, err := ReadEnvelope(strings.NewReader(`{"data":{}}`), "")
	if err != nil {
		t.Fatalf("ReadEnvelope stdin: %v", err)
	}
	if string(got) != `{"data":{}}` {
		t.Fatalf("got %q", got)
	}

	if _, err := ReadEnvelope(errReader{}, ""); err == nil || !strings.Contains(err.Error(), "stdin") {
		t.Fatalf("expected stdin read error, got %v", err)
	}

	file := filepath.Join(t.TempDir(), "env.json")
	if err := os.WriteFile(file, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = ReadEnvelope(strings.NewReader("ignored"), file)
	if err != nil {
		t.Fatalf("ReadEnvelope file: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Fatalf("got %q", got)
	}

	if _, err := ReadEnvelope(strings.NewReader(""), filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected error for missing file")
	}
}
