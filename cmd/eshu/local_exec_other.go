// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

//go:build !unix

package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"
)

// execLocalProcess runs eshu-local as a child on platforms without
// process replacement, forwarding stdio verbatim and preserving the exact
// exit code through commandExitError (consumed by main).
func execLocalProcess(cmd *cobra.Command, binary string, argv []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	child := exec.CommandContext(ctx, binary, argv[1:]...) // #nosec G204 -- binary is resolved by resolveLocalBinary (env/sibling/PATH, never self); argv elements are program-constructed, never a shell string
	child.Stdin = cmd.InOrStdin()
	child.Stdout = cmd.OutOrStdout()
	child.Stderr = cmd.ErrOrStderr()
	if err := child.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if code <= 0 {
				code = 1
			}
			return commandExitError{message: fmt.Sprintf("%s exited: %v", argv[0], err), code: code}
		}
		return err
	}
	return nil
}
