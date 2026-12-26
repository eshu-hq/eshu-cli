// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// captureProcessStdout redirects the process stdout fd into a pipe and
// returns a reader func that restores stdout and drains what RunE printed.
// printJSON writes to os.Stdout, so command tests assert on bytes rather
// than on a buffer the command owns.
func captureProcessStdout(t *testing.T) func() []byte {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	return func() []byte {
		if err := w.Close(); err != nil {
			t.Fatalf("close pipe writer: %v", err)
		}
		out, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("read pipe: %v", err)
		}
		return out
	}
}

func captureProcessStreams(t *testing.T, fn func()) (string, string) {
	t.Helper()

	origStdout := os.Stdout
	origStderr := os.Stderr

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		t.Fatalf("stderr pipe: %v", err)
	}

	os.Stdout = outW
	os.Stderr = errW
	defer func() {
		os.Stdout = origStdout
		os.Stderr = origStderr
	}()

	fn()

	if err := outW.Close(); err != nil {
		t.Fatalf("close stdout pipe writer: %v", err)
	}
	if err := errW.Close(); err != nil {
		t.Fatalf("close stderr pipe writer: %v", err)
	}

	outBytes, err := io.ReadAll(outR)
	if err != nil {
		t.Fatalf("read stdout pipe: %v", err)
	}
	errBytes, err := io.ReadAll(errR)
	if err != nil {
		t.Fatalf("read stderr pipe: %v", err)
	}
	_ = outR.Close()
	_ = errR.Close()

	return string(outBytes), string(errBytes)
}

func TestInstallCommandRegisteredAsRemovedStub(t *testing.T) {
	lockCommandTree(t)

	installCmd, _, err := rootCmd.Find([]string{"install"})
	if err != nil {
		t.Fatalf("find install: %v", err)
	}
	if installCmd == nil || installCmd.Name() != "install" {
		t.Fatal("install command not registered")
	}
	if !strings.HasPrefix(installCmd.Short, "Removed:") {
		t.Fatalf("install Short = %q, want Removed: prefix", installCmd.Short)
	}
	if strings.HasPrefix(installCmd.Short, "STUB:") {
		t.Fatalf("install Short = %q, must not use STUB: prefix", installCmd.Short)
	}

	nornicdbCmd, _, err := rootCmd.Find([]string{"install", "nornicdb"})
	if err != nil {
		t.Fatalf("find install nornicdb: %v", err)
	}
	if nornicdbCmd == nil || nornicdbCmd.Name() != "nornicdb" {
		t.Fatal("install nornicdb command not registered")
	}
	if !strings.HasPrefix(nornicdbCmd.Short, "Removed:") {
		t.Fatalf("install nornicdb Short = %q, want Removed: prefix", nornicdbCmd.Short)
	}
	if strings.HasPrefix(nornicdbCmd.Short, "STUB:") {
		t.Fatalf("install nornicdb Short = %q, must not use STUB: prefix", nornicdbCmd.Short)
	}

	for _, flag := range []string{"from", "sha256", "force", "full"} {
		if nornicdbCmd.Flags().Lookup(flag) == nil {
			t.Fatalf("install nornicdb misses legacy flag --%s", flag)
		}
	}
}

func TestInstallNornicDBStubFailsClosedWithGuidance(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{
			name: "no flags",
			args: []string{"nornicdb"},
		},
		{
			name: "from local path",
			args: []string{"nornicdb", "--from", "/tmp/fake"},
		},
		{
			name: "from remote with sha256",
			args: []string{
				"nornicdb",
				"--from", "https://example.com/x.tgz",
				"--sha256", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			},
		},
		{
			name: "force",
			args: []string{"nornicdb", "--force"},
		},
		{
			name: "full",
			args: []string{"nornicdb", "--full"},
		},
		{
			name: "positional args",
			args: []string{"nornicdb", "extra", "arg"},
		},
		{
			name: "combined legacy flags and args",
			args: []string{"nornicdb", "--from", "/tmp/fake", "--force", "--full", "extra"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("ESHU_HOME", home)

			cmd := newInstallCommand()
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			cmd.SetArgs(tc.args)

			var runErr error
			stdout, stderr := captureProcessStreams(t, func() {
				runErr = cmd.Execute()
			})

			if runErr == nil {
				t.Fatalf("Execute(%v) returned nil error, want removed-command error", tc.args)
			}
			if !strings.Contains(strings.ToLower(runErr.Error()), "removed") {
				t.Fatalf("error = %q, want message containing \"removed\"", runErr.Error())
			}

			exitCode := 1
			var coded interface{ ExitCode() int }
			if errors.As(runErr, &coded) {
				exitCode = coded.ExitCode()
			}
			if exitCode != 1 {
				t.Fatalf("exit code = %d, want 1", exitCode)
			}

			if !strings.Contains(stderr, `"eshu install nornicdb" has been removed`) {
				t.Fatalf("stderr = %q, want removed-command banner", stderr)
			}
			for _, want := range []string{
				"Neo4j",
				"eshu neo4j setup",
				"eshu-deploy",
				"embedded NornicDB",
				"core `eshu` binary",
				"./scripts/install-local-binaries.sh",
			} {
				if !strings.Contains(stdout, want) {
					t.Fatalf("stdout guidance = %q, missing %q", stdout, want)
				}
			}

			entries, err := os.ReadDir(home)
			if err != nil {
				t.Fatalf("read ESHU_HOME: %v", err)
			}
			if len(entries) != 0 {
				t.Fatalf("ESHU_HOME not empty after removed stub: got %d entries", len(entries))
			}
		})
	}
}
