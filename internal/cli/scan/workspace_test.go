// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package scan

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveHomeDir(t *testing.T) {
	t.Parallel()
	homeErr := errors.New("no home")
	okHome := func() (string, error) { return "/home/alice", nil }
	errHome := func() (string, error) { return "", homeErr }
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	got, err := resolveHomeDir(env(map[string]string{"ESHU_HOME": "~/custom-eshu"}), okHome, "linux")
	if err != nil || got != "/home/alice/custom-eshu" {
		t.Fatalf("ESHU_HOME tilde = (%q, %v)", got, err)
	}
	if _, err := resolveHomeDir(env(map[string]string{"ESHU_HOME": "~/custom"}), errHome, "linux"); err == nil {
		t.Fatal("expected error when home fails during tilde expansion")
	}
	got, err = resolveHomeDir(env(nil), okHome, "darwin")
	if err != nil || got != filepath.Join("/home/alice", "Library", "Application Support", "eshu") {
		t.Fatalf("darwin = (%q, %v)", got, err)
	}
	if _, err := resolveHomeDir(env(nil), errHome, "darwin"); err == nil {
		t.Fatal("expected darwin home error")
	}
	got, err = resolveHomeDir(env(map[string]string{"LOCALAPPDATA": "/app/local"}), okHome, "windows")
	if err != nil || got != filepath.Join("/app/local", "eshu") {
		t.Fatalf("windows LOCALAPPDATA = (%q, %v)", got, err)
	}
	got, err = resolveHomeDir(env(nil), okHome, "windows")
	if err != nil || got != filepath.Join("/home/alice", "AppData", "Local", "eshu") {
		t.Fatalf("windows default = (%q, %v)", got, err)
	}
	if _, err := resolveHomeDir(env(nil), errHome, "windows"); err == nil {
		t.Fatal("expected windows home error")
	}
	got, err = resolveHomeDir(env(map[string]string{"XDG_DATA_HOME": "~/xdg"}), okHome, "linux")
	if err != nil || got != filepath.Join("/home/alice", "xdg", "eshu") {
		t.Fatalf("linux XDG = (%q, %v)", got, err)
	}
	if _, err := resolveHomeDir(env(map[string]string{"XDG_DATA_HOME": "~/xdg"}), errHome, "linux"); err == nil {
		t.Fatal("expected linux XDG home error")
	}
	got, err = resolveHomeDir(env(nil), okHome, "linux")
	if err != nil || got != filepath.Join("/home/alice", ".local", "share", "eshu") {
		t.Fatalf("linux default = (%q, %v)", got, err)
	}
	if _, err := resolveHomeDir(env(nil), errHome, "linux"); err == nil {
		t.Fatal("expected linux default home error")
	}
}

func TestResolveWorkspaceRootAndReposDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ws := filepath.Join(root, "ws")
	sub := filepath.Join(ws, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := resolveWorkspaceRoot(file, "")
	if err != nil {
		t.Fatalf("resolve plain file dir: %v", err)
	}
	resolvedSub, _ := filepath.EvalSymlinks(sub)
	if got != resolvedSub {
		t.Fatalf("got %q want %q", got, resolvedSub)
	}

	if err := os.Mkdir(filepath.Join(ws, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolvedWS, _ := filepath.EvalSymlinks(ws)
	got, err = resolveWorkspaceRoot(sub, "")
	if err != nil || got != resolvedWS {
		t.Fatalf("git root = (%q, %v), want %q", got, err, resolvedWS)
	}

	if err := os.WriteFile(filepath.Join(ws, ".eshu.yaml"), []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = resolveWorkspaceRoot(sub, "")
	if err != nil || got != resolvedWS {
		t.Fatalf("eshu.yaml root = (%q, %v), want %q", got, err, resolvedWS)
	}

	got, err = resolveWorkspaceRoot(sub, sub)
	if err != nil || got != resolvedSub {
		t.Fatalf("explicit root = (%q, %v), want %q", got, err, resolvedSub)
	}

	if _, err := resolveWorkspaceRoot(filepath.Join(root, "missing"), ""); err == nil {
		t.Fatal("expected error for missing path")
	}

	reposDir, err := resolveReposDir(func(k string) string {
		if k == "ESHU_HOME" {
			return root
		}
		return ""
	}, os.UserHomeDir, "darwin", ws)
	if err != nil {
		t.Fatalf("resolveReposDir: %v", err)
	}
	if !strings.HasSuffix(reposDir, filepath.Join("cache", "repos")) {
		t.Fatalf("reposDir = %q, want .../cache/repos", reposDir)
	}
	if _, err := resolveReposDir(func(string) string { return "" }, func() (string, error) {
		return "", errors.New("no home")
	}, "linux", ws); err == nil {
		t.Fatal("expected home error")
	}
	if _, err := resolveReposDir(func(k string) string {
		if k == "ESHU_HOME" {
			return root
		}
		return ""
	}, os.UserHomeDir, "linux", filepath.Join(root, "missing")); err == nil {
		t.Fatal("expected missing root error")
	}
}
