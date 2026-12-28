// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

//go:build unix

package main

import (
	"os"
	"syscall"

	"github.com/spf13/cobra"
)

// localSyscallExec replaces the current process image. It is a seam like
// indexExec in basic.go: tests substitute it so a test binary never execs.
var localSyscallExec = func(binary string, args []string, env []string) error {
	return syscall.Exec(binary, args, env)
} // #nosec G204, G702 -- binary is resolved by resolveLocalBinary (env/sibling/PATH, never self); args are program-constructed argv elements, never a shell string

// execLocalProcess replaces eshu with eshu-local on Unix so stdio MCP
// JSON-RPC pipes have zero extra parent process. It returns only when the
// exec itself fails; on success the process image is eshu-local.
func execLocalProcess(_ *cobra.Command, binary string, argv []string) error {
	return localSyscallExec(binary, argv, os.Environ())
}
