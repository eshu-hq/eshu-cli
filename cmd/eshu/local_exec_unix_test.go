// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

//go:build unix

package main

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

// TestExecLocalProcessDelegatesToSyscallSeam pins the unix exec path:
// execLocalProcess must hand the resolved binary, argv, and the full
// environment to the localSyscallExec seam exactly once, and propagate
// its error unwrapped at this layer (the caller wraps it).
func TestExecLocalProcessDelegatesToSyscallSeam(t *testing.T) {
	orig := localSyscallExec
	t.Cleanup(func() { localSyscallExec = orig })

	sentinel := errors.New("seam blew up")
	var gotBinary string
	var gotArgs, gotEnv []string
	localSyscallExec = func(binary string, args []string, env []string) error {
		gotBinary = binary
		gotArgs = append([]string{}, args...)
		gotEnv = append([]string{}, env...)
		return sentinel
	}

	argv := []string{"/fake/eshu-local", "index", "--path", "/tmp/x"}
	err := execLocalProcess(&cobra.Command{Use: "index"}, "/fake/eshu-local", argv)
	if !errors.Is(err, sentinel) {
		t.Fatalf("execLocalProcess error = %v, want seam sentinel", err)
	}
	if gotBinary != "/fake/eshu-local" {
		t.Fatalf("seam binary = %q, want %q", gotBinary, "/fake/eshu-local")
	}
	if !slices.Equal(gotArgs, argv) {
		t.Fatalf("seam args = %q, want %q", gotArgs, argv)
	}
	if !slices.Equal(gotEnv, os.Environ()) {
		t.Fatalf("seam env must be os.Environ() verbatim (%d entries, got %d)", len(os.Environ()), len(gotEnv))
	}
}
