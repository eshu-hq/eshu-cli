// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// writeLocalFakeFile creates a regular file at path, executable when execBit
// is true, so resolution tests can arrange sibling/PATH candidates without a
// real eshu-local build.
func writeLocalFakeFile(t *testing.T, path string, execBit bool) string {
	t.Helper()
	perm := os.FileMode(0o644)
	if execBit {
		perm = 0o755
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), perm); err != nil {
		t.Fatalf("write fake binary %s: %v", path, err)
	}
	return path
}

// stubLocalExecProcess replaces the process-exec seam with a recorder and
// restores it when the test ends.
func stubLocalExecProcess(t *testing.T, fn func(cmd *cobra.Command, binary string, argv []string) error) {
	t.Helper()
	orig := localExecProcess
	localExecProcess = fn
	t.Cleanup(func() { localExecProcess = orig })
}

func TestLocalCommandsRegisteredWithVerbatimFlags(t *testing.T) {
	lockCommandTree(t)
	parent, _, err := rootCmd.Find([]string{"local"})
	if err != nil || parent == nil || parent.Name() != "local" {
		t.Fatalf("local parent not registered: cmd=%v err=%v", parent, err)
	}
	for _, sub := range []string{"index", "dead-code", "mcp", "hooks"} {
		cmd, _, err := parent.Find([]string{sub})
		if err != nil || cmd == nil || cmd.Name() != sub {
			t.Fatalf("local %s not registered: cmd=%v err=%v", sub, cmd, err)
		}
		if !cmd.DisableFlagParsing {
			t.Fatalf("local %s must disable flag parsing so companion flags pass verbatim", sub)
		}
	}
}

func TestLocalParentHelpNamesSubcommandsAndResolution(t *testing.T) {
	lockCommandTree(t)
	parent, _, err := rootCmd.Find([]string{"local"})
	if err != nil || parent == nil {
		t.Fatalf("find local: %v", err)
	}
	var out bytes.Buffer
	parent.SetOut(&out)
	parent.SetErr(&out)
	if err := parent.Help(); err != nil {
		t.Fatalf("local help: %v", err)
	}
	for _, want := range []string{"index", "dead-code", "mcp", "hooks", "ESHU_LOCAL_BIN", "eshu-local", "github.com/eshu-hq/eshu-local"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("local help missing %q in:\n%s", want, out.String())
		}
	}
}

func TestResolveLocalBinaryEnvVarWins(t *testing.T) {
	dir := t.TempDir()
	target := writeLocalFakeFile(t, filepath.Join(dir, "custom-local"), true)
	self := writeLocalFakeFile(t, filepath.Join(dir, "eshu"), true)
	writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", target)
	t.Setenv("PATH", dir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != target {
		t.Fatalf("resolveLocalBinary = %q, want ESHU_LOCAL_BIN target %q", got, target)
	}
}

func TestResolveLocalBinaryEnvVarBareNameUsesPath(t *testing.T) {
	dir := t.TempDir()
	target := writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", "eshu-local")
	t.Setenv("PATH", dir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != target {
		t.Fatalf("resolveLocalBinary = %q, want %q", got, target)
	}
}

func TestResolveLocalBinaryEnvVarMissingFailsClosed(t *testing.T) {
	dir := t.TempDir()
	// A valid PATH candidate exists, but an explicit ESHU_LOCAL_BIN that does
	// not resolve must fail closed rather than silently fall back.
	writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", filepath.Join(dir, "does-not-exist"))
	t.Setenv("PATH", dir)

	_, err := resolveLocalBinary(self)
	assertLocalMissingError(t, err)
}

func TestResolveLocalBinaryEnvVarSelfRefused(t *testing.T) {
	dir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(dir, "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", self)
	t.Setenv("PATH", dir)

	_, err := resolveLocalBinary(self)
	assertLocalMissingError(t, err)
}

func TestResolveLocalBinarySiblingBeatsPath(t *testing.T) {
	selfDir := t.TempDir()
	pathDir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu"), true)
	sibling := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu-local"), true)
	writeLocalFakeFile(t, filepath.Join(pathDir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", pathDir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != sibling {
		t.Fatalf("resolveLocalBinary = %q, want sibling %q", got, sibling)
	}
}

func TestResolveLocalBinaryPathFallbackSkipsNonExecutableSibling(t *testing.T) {
	selfDir := t.TempDir()
	pathDir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu"), true)
	writeLocalFakeFile(t, filepath.Join(selfDir, "eshu-local"), false)
	onPath := writeLocalFakeFile(t, filepath.Join(pathDir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", pathDir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != onPath {
		t.Fatalf("resolveLocalBinary = %q, want PATH candidate %q", got, onPath)
	}
}

func TestResolveLocalBinaryPathSkipsSelf(t *testing.T) {
	selfDir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu"), true)
	shadowDir := t.TempDir()
	if err := os.Symlink(self, filepath.Join(shadowDir, "eshu-local")); err != nil {
		t.Fatalf("symlink self shadow: %v", err)
	}
	realDir := t.TempDir()
	onPath := writeLocalFakeFile(t, filepath.Join(realDir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", shadowDir+string(os.PathListSeparator)+realDir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != onPath {
		t.Fatalf("resolveLocalBinary = %q, want %q (self shadow skipped)", got, onPath)
	}
}

func TestResolveLocalBinaryMissingNamesInstallHint(t *testing.T) {
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", t.TempDir())

	_, err := resolveLocalBinary(self)
	assertLocalMissingError(t, err)

	_, err = resolveLocalBinary("")
	assertLocalMissingError(t, err)
}

func assertLocalMissingError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("want resolution error, got nil")
	}
	for _, want := range []string{"eshu-local", "ESHU_LOCAL_BIN", "github.com/eshu-hq/eshu-local"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err.Error(), want)
		}
	}
}

func TestRunLocalDelegationForwardsSubcommandAndArgsVerbatim(t *testing.T) {
	dir := t.TempDir()
	target := writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", target)

	var gotBinary string
	var gotArgv []string
	stubLocalExecProcess(t, func(_ *cobra.Command, binary string, argv []string) error {
		gotBinary = binary
		gotArgv = append([]string{}, argv...)
		return nil
	})

	run := runLocalDelegation("index")
	if err := run(&cobra.Command{Use: "index"}, []string{"--path", "/tmp/x", "--bogus-flag", "v"}); err != nil {
		t.Fatalf("runLocalDelegation: %v", err)
	}
	if gotBinary != target {
		t.Fatalf("exec binary = %q, want resolved %q", gotBinary, target)
	}
	want := []string{target, "index", "--path", "/tmp/x", "--bogus-flag", "v"}
	if strings.Join(gotArgv, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("argv = %q, want %q", gotArgv, want)
	}
}

func TestRunLocalDelegationWrapsExecFailure(t *testing.T) {
	dir := t.TempDir()
	target := writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", target)
	sentinel := errors.New("exec blew up")
	stubLocalExecProcess(t, func(_ *cobra.Command, _ string, _ []string) error {
		return sentinel
	})

	err := runLocalDelegation("mcp")(&cobra.Command{Use: "mcp"}, []string{"--stdio"})
	if !errors.Is(err, sentinel) {
		t.Fatalf("runLocalDelegation error = %v, want wrapped sentinel", err)
	}
}

func TestRunLocalDelegationMissingBinaryFailsBeforeExec(t *testing.T) {
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", t.TempDir())
	origSelf := localSelfExecutable
	localSelfExecutable = func() (string, error) {
		return writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true), nil
	}
	t.Cleanup(func() { localSelfExecutable = origSelf })

	called := false
	stubLocalExecProcess(t, func(_ *cobra.Command, _ string, _ []string) error {
		called = true
		return nil
	})

	err := runLocalDelegation("hooks")(&cobra.Command{Use: "hooks"}, nil)
	assertLocalMissingError(t, err)
	if called {
		t.Fatal("exec seam must not run when binary resolution fails")
	}
}

func TestLocalSelfExecutableErrorFailsClosed(t *testing.T) {
	t.Setenv("ESHU_LOCAL_BIN", "")
	origSelf := localSelfExecutable
	localSelfExecutable = func() (string, error) { return "", errors.New("no self") }
	t.Cleanup(func() { localSelfExecutable = origSelf })

	err := runLocalDelegation("dead-code")(&cobra.Command{Use: "dead-code"}, nil)
	assertLocalMissingError(t, err)
}

func TestResolveLocalBinarySkipsCwdFromEmptyAndRelativePATH(t *testing.T) {
	cwd := t.TempDir()
	writeLocalFakeFile(t, filepath.Join(cwd, localBinaryName), true)
	t.Chdir(cwd)
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	// A trailing colon yields an empty entry (cwd in shell semantics, and
	// the old dir == "" -> "." mapping); "." and "rel" are relative. None
	// may resolve to the executable ./eshu-local planted in the CWD.
	for _, path := range []string{"/nonexistent-eshu-dir:", ".", "rel", ":/nonexistent-eshu-dir", ":"} {
		t.Setenv("ESHU_LOCAL_BIN", "")
		t.Setenv("PATH", path)
		got, err := resolveLocalBinary(self)
		if err == nil {
			t.Fatalf("PATH=%q resolved to %q; the CWD binary must never execute", path, got)
		}
		assertLocalMissingError(t, err)
	}
}

func TestResolveLocalBinaryWhitespaceEnvFailsClosed(t *testing.T) {
	dir := t.TempDir()
	writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", "   ")
	t.Setenv("PATH", dir)

	_, err := resolveLocalBinary(self)
	assertLocalMissingError(t, err)
}

func TestResolveLocalBinarySymlinkedSelfFindsResolvedSibling(t *testing.T) {
	realDir := t.TempDir()
	linkDir := t.TempDir()
	real := writeLocalFakeFile(t, filepath.Join(realDir, "eshu"), true)
	sibling := writeLocalFakeFile(t, filepath.Join(realDir, "eshu-local"), true)
	link := filepath.Join(linkDir, "eshu")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("symlink eshu into %s: %v", linkDir, err)
	}
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", t.TempDir())

	got, err := resolveLocalBinary(link)
	if err != nil {
		t.Fatalf("resolveLocalBinary(symlinked self): %v", err)
	}
	if got != sibling {
		t.Fatalf("resolveLocalBinary = %q, want resolved-dir sibling %q", got, sibling)
	}
}

func TestResolveLocalBinaryEnvSymlinkToSelfRefused(t *testing.T) {
	dir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(dir, "eshu"), true)
	link := filepath.Join(dir, "alias-local")
	if err := os.Symlink(self, link); err != nil {
		t.Fatalf("symlink alias-local to self: %v", err)
	}
	t.Setenv("ESHU_LOCAL_BIN", link)
	t.Setenv("PATH", dir)

	_, err := resolveLocalBinary(self)
	assertLocalMissingError(t, err)
}

func TestResolveLocalBinaryEnvSymlinkToValidAccepted(t *testing.T) {
	dir := t.TempDir()
	valid := writeLocalFakeFile(t, filepath.Join(dir, "real-local"), true)
	link := filepath.Join(dir, "alias-local")
	if err := os.Symlink(valid, link); err != nil {
		t.Fatalf("symlink alias-local to companion: %v", err)
	}
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("ESHU_LOCAL_BIN", link)
	t.Setenv("PATH", t.TempDir())

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != link {
		t.Fatalf("resolveLocalBinary = %q, want env symlink %q", got, link)
	}
}

func TestResolveLocalBinarySiblingSymlinkToSelfFallsThroughToPATH(t *testing.T) {
	selfDir := t.TempDir()
	pathDir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu"), true)
	if err := os.Symlink(self, filepath.Join(selfDir, "eshu-local")); err != nil {
		t.Fatalf("symlink sibling to self: %v", err)
	}
	onPath := writeLocalFakeFile(t, filepath.Join(pathDir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", pathDir)

	got, err := resolveLocalBinary(self)
	if err != nil {
		t.Fatalf("resolveLocalBinary: %v", err)
	}
	if got != onPath {
		t.Fatalf("resolveLocalBinary = %q, want PATH candidate %q (self sibling skipped)", got, onPath)
	}
}

func TestResolveLocalBinaryNonExecutableAndDirectoryFailClosed(t *testing.T) {
	dir := t.TempDir()
	self := writeLocalFakeFile(t, filepath.Join(t.TempDir(), "eshu"), true)
	t.Setenv("PATH", dir)

	nonExec := writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), false)
	t.Setenv("ESHU_LOCAL_BIN", nonExec)
	if _, err := resolveLocalBinary(self); err == nil {
		t.Fatal("non-executable ESHU_LOCAL_BIN must fail closed")
	}

	asDir := filepath.Join(dir, "local-as-dir")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", asDir, err)
	}
	t.Setenv("ESHU_LOCAL_BIN", asDir)
	if _, err := resolveLocalBinary(self); err == nil {
		t.Fatal("directory ESHU_LOCAL_BIN must fail closed")
	}

	// A sibling that is a directory falls through to a valid PATH hit.
	selfDir := t.TempDir()
	self2 := writeLocalFakeFile(t, filepath.Join(selfDir, "eshu"), true)
	if err := os.Mkdir(filepath.Join(selfDir, "eshu-local"), 0o755); err != nil {
		t.Fatalf("mkdir sibling dir: %v", err)
	}
	pathDir := t.TempDir()
	onPath := writeLocalFakeFile(t, filepath.Join(pathDir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", "")
	t.Setenv("PATH", pathDir)
	got, err := resolveLocalBinary(self2)
	if err != nil {
		t.Fatalf("resolveLocalBinary with directory sibling: %v", err)
	}
	if got != onPath {
		t.Fatalf("resolveLocalBinary = %q, want PATH candidate %q", got, onPath)
	}
}

// executeLocalRoot runs the shared root command tree with args and
// rootCmd's streams captured, restoring them afterwards.
func executeLocalRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var streams bytes.Buffer
	rootCmd.SetOut(&streams)
	rootCmd.SetErr(&streams)
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})
	err := rootCmd.Execute()
	return streams.String(), err
}

func TestLocalRootDispatchForwardsVerbatim(t *testing.T) {
	lockCommandTree(t)
	dir := t.TempDir()
	target := writeLocalFakeFile(t, filepath.Join(dir, "eshu-local"), true)
	t.Setenv("ESHU_LOCAL_BIN", target)

	var gotBinary string
	var gotArgv []string
	stubLocalExecProcess(t, func(_ *cobra.Command, binary string, argv []string) error {
		gotBinary = binary
		gotArgv = append([]string{}, argv...)
		return nil
	})

	out, err := executeLocalRoot(t, "local", "index", "--help", "-V", "--database", "x")
	if err != nil {
		t.Fatalf("root dispatch eshu local index: %v (output: %s)", err, out)
	}
	if gotBinary != target {
		t.Fatalf("exec binary = %q, want %q", gotBinary, target)
	}
	want := []string{target, "index", "--help", "-V", "--database", "x"}
	if strings.Join(gotArgv, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("argv = %q, want verbatim %q", gotArgv, want)
	}
}

func TestLocalUnknownSubcommandFailsNonZero(t *testing.T) {
	lockCommandTree(t)
	out, err := executeLocalRoot(t, "local", "unknown")
	if err == nil {
		t.Fatalf("eshu local unknown must fail non-zero (output: %s)", out)
	}
}

func TestLocalBareAndHelpExitZero(t *testing.T) {
	lockCommandTree(t)
	for _, args := range [][]string{{"local"}, {"local", "--help"}} {
		var streams bytes.Buffer
		rootCmd.SetOut(&streams)
		rootCmd.SetErr(&streams)
		rootCmd.SetArgs(args)
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("eshu %v must exit 0: %v (output: %s)", args, err, streams.String())
		}
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	}
}
