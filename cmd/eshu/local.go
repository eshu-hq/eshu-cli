// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// localBinaryName is the companion binary `eshu local` delegates to. The
// companion owns every CGO/SQLite/tree-sitter dependency; eshu-cli stays
// pure Go and only resolves and execs it.
const localBinaryName = "eshu-local"

// localBinEnvVar names an explicit eshu-local binary path or PATH name.
const localBinEnvVar = "ESHU_LOCAL_BIN"

// localCompanionRepo is where operators install eshu-local from.
const localCompanionRepo = "github.com/eshu-hq/eshu-local"

var (
	localLookPath       = exec.LookPath
	localSelfExecutable = os.Executable
	// localExecProcess replaces the current process with eshu-local on Unix
	// (syscall.Exec, see local_exec_unix.go) or runs it as a child elsewhere
	// (see local_exec_other.go). Tests substitute it; production code never
	// reassigns it.
	localExecProcess = execLocalProcess
)

const localParentLong = `Delegate to the eshu-local companion binary (local SQLite code graph).
eshu-cli stays pure Go: it resolves eshu-local and replaces itself with it,
so flags pass through verbatim and stdio MCP traffic keeps a zero-process hop.

Binary resolution order (strict, no silent fallback past an explicit choice):
  1. ESHU_LOCAL_BIN, when set: it must resolve (exec.LookPath) and must not
     be the running eshu binary itself, or delegation fails closed.
  2. A sibling eshu-local next to the running eshu binary (or next to
     its symlink target when eshu itself is invoked through a symlink).
  3. eshu-local on PATH (the running eshu binary is skipped).

Install eshu-local from github.com/eshu-hq/eshu-local.`

// newLocalParentCommand builds the `eshu local` family. Every subcommand
// disables flag parsing so companion flags (including --help) reach
// eshu-local verbatim instead of drifting against a second flag table here.
func newLocalParentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "local",
		Short: "Delegate to the eshu-local companion (local SQLite code graph)",
		Long:  localParentLong,
		Args:  cobra.NoArgs,
		// Mirror newDemoCommand: bare `eshu local` prints help and exits
		// 0, while `eshu local <unknown>` fails non-zero via Args instead
		// of silently exiting 0.
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			return c.Help()
		},
	}
	subs := []struct {
		name  string
		short string
	}{
		{"index", "Delegate to 'eshu-local index': build the local SQLite code graph"},
		{"dead-code", "Delegate to 'eshu-local dead-code': find dead code in the local graph"},
		{"mcp", "Delegate to 'eshu-local mcp': serve the local MCP server over stdio"},
		{"hooks", "Delegate to 'eshu-local hooks': install local assistant hooks"},
	}
	for _, s := range subs {
		s := s
		cmd.AddCommand(&cobra.Command{
			Use:                s.name + " [args...]",
			Short:              s.short,
			DisableFlagParsing: true,
			Args:               cobra.ArbitraryArgs,
			RunE:               runLocalDelegation(s.name),
		})
	}
	return cmd
}

func init() {
	rootCmd.AddCommand(newLocalParentCommand())
}

// runLocalDelegation resolves eshu-local and execs it as
// `eshu-local <sub> [args...]`, forwarding args verbatim.
func runLocalDelegation(sub string) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		selfExe, err := localSelfExecutable()
		if err != nil {
			return localBinaryError(fmt.Sprintf("locate the running eshu binary: %v", err))
		}
		binary, err := resolveLocalBinary(selfExe)
		if err != nil {
			return err
		}
		argv := append([]string{binary, sub}, args...)
		if err := localExecProcess(cmd, binary, argv); err != nil {
			return fmt.Errorf("exec eshu-local %s: %w", sub, err)
		}
		return nil
	}
}

// resolveLocalBinary implements the strict order documented on the parent
// command. An explicit ESHU_LOCAL_BIN that fails to resolve, or resolves to
// the running binary itself, fails closed: the sibling/PATH steps never
// silently substitute for it, and the running binary is never re-execed.
func resolveLocalBinary(selfExe string) (string, error) {
	if raw := os.Getenv(localBinEnvVar); raw != "" {
		explicit := strings.TrimSpace(raw)
		if explicit == "" {
			return "", localBinaryError(fmt.Sprintf("%s=%q is blank (whitespace-only values fail closed)", localBinEnvVar, raw))
		}
		resolved, err := localLookPath(explicit)
		if err != nil {
			return "", localBinaryError(fmt.Sprintf("%s=%q could not be resolved: %v", localBinEnvVar, explicit, err))
		}
		if sameLocalFile(resolved, selfExe) {
			return "", localBinaryError(fmt.Sprintf("%s=%q resolves to the running eshu binary (self-exec refused)", localBinEnvVar, explicit))
		}
		return resolved, nil
	}

	if selfExe != "" {
		// Check next to the running binary as invoked, and — when the
		// running binary is itself a symlink (e.g. /usr/local/bin/eshu
		// -> /opt/eshu/eshu on macOS) — next to its resolved target.
		// A sibling that is the running binary itself (symlink to self)
		// is skipped so resolution falls through to PATH.
		siblingDirs := []string{filepath.Dir(selfExe)}
		if resolved, err := filepath.EvalSymlinks(selfExe); err == nil {
			if resolvedDir := filepath.Dir(resolved); resolvedDir != siblingDirs[0] {
				siblingDirs = append(siblingDirs, resolvedDir)
			}
		}
		for _, dir := range siblingDirs {
			sibling := filepath.Join(dir, localBinaryName)
			if isLocalExecutableFile(sibling) && !sameLocalFile(sibling, selfExe) {
				return sibling, nil
			}
		}
	}

	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		// Empty entries (leading/trailing/doubled colons) and relative
		// entries would resolve against the process CWD; never execute
		// a binary planted there by the working directory.
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, localBinaryName)
		if !isLocalExecutableFile(candidate) || sameLocalFile(candidate, selfExe) {
			continue
		}
		return candidate, nil
	}

	return "", localBinaryError("no executable eshu-local found next to the eshu binary or on PATH")
}

// localBinaryError names the binary, the env override, and the install repo
// in every resolution failure so an operator can fix it without help output.
func localBinaryError(detail string) error {
	return fmt.Errorf("eshu-local companion binary unavailable: %s; install eshu-local from %s and place it next to eshu or on PATH, or set %s to its path",
		detail, localCompanionRepo, localBinEnvVar)
}

func isLocalExecutableFile(path string) bool {
	info, err := os.Stat(path) // #nosec G703 -- path is built from the operator-controlled sibling/PATH/env resolution above; traversal there is operator-controlled, not an HTTP attack surface
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

func sameLocalFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	infoA, errA := os.Stat(a) // #nosec G703 -- both paths come from the operator-controlled resolution above (self exe, env, sibling, PATH); see isLocalExecutableFile
	infoB, errB := os.Stat(b) // #nosec G703 -- see isLocalExecutableFile
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
