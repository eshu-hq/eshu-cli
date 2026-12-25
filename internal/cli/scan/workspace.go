// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const eshuHomeEnvVar = "ESHU_HOME"

// resolveHomeDir resolves the per-user Eshu home root, matching the managed
// home layout in internal/cli/graphinstall/home.go: ESHU_HOME wins verbatim
// with a leading ~ expanded and no "eshu" segment appended; otherwise the
// platform default (macOS Library, Windows LOCALAPPDATA/USERPROFILE, Linux
// XDG_DATA_HOME then ~/.local/share) with an "eshu" segment.
func resolveHomeDir(getenv func(string) string, userHomeDir func() (string, error), goos string) (string, error) {
	if value := strings.TrimSpace(getenv(eshuHomeEnvVar)); value != "" {
		return expandHome(value, userHomeDir)
	}

	switch goos {
	case "darwin":
		home, err := userHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home: %w", err)
		}
		return filepath.Join(home, "Library", "Application Support", "eshu"), nil
	case "windows":
		if value := strings.TrimSpace(getenv("LOCALAPPDATA")); value != "" {
			return filepath.Join(value, "eshu"), nil
		}
		home, err := userHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home: %w", err)
		}
		return filepath.Join(home, "AppData", "Local", "eshu"), nil
	default:
		if value := strings.TrimSpace(getenv("XDG_DATA_HOME")); value != "" {
			expanded, err := expandHome(value, userHomeDir)
			if err != nil {
				return "", err
			}
			return filepath.Join(expanded, "eshu"), nil
		}
		home, err := userHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home: %w", err)
		}
		return filepath.Join(home, ".local", "share", "eshu"), nil
	}
}

func expandHome(path string, userHomeDir func() (string, error)) (string, error) {
	if !strings.HasPrefix(path, "~") {
		return path, nil
	}
	home, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
}

// resolveWorkspaceRoot resolves the canonical workspace root starting at
// startPath. An explicitRoot overrides detection; otherwise the directory walk
// prefers the nearest ancestor with .eshu.yaml, then .git, then startPath.
func resolveWorkspaceRoot(startPath, explicitRoot string) (string, error) {
	if explicitRoot != "" {
		return resolveExistingDir(explicitRoot)
	}

	startDir, err := resolveExistingDir(startPath)
	if err != nil {
		return "", err
	}

	if root, ok, err := findAncestorWithMarker(startDir, ".eshu.yaml"); err != nil {
		return "", err
	} else if ok {
		return root, nil
	}

	if root, ok, err := findAncestorWithMarker(startDir, ".git"); err != nil {
		return "", err
	} else if ok {
		return root, nil
	}

	return startDir, nil
}

// resolveReposDir computes the per-workspace repository cache path
// (<home>/local/workspaces/<workspace-id>/cache/repos) without importing
// core's eshulocal package.
func resolveReposDir(getenv func(string) string, userHomeDir func() (string, error), goos, workspaceRoot string) (string, error) {
	homeDir, err := resolveHomeDir(getenv, userHomeDir, goos)
	if err != nil {
		return "", err
	}
	root, err := resolveExistingDir(workspaceRoot)
	if err != nil {
		return "", err
	}
	normalized := filepath.ToSlash(root)
	if goos == "windows" || goos == "darwin" {
		normalized = strings.ToLower(normalized)
	}
	sum := sha256.Sum256([]byte(normalized))
	workspaceID := hex.EncodeToString(sum[:20])
	return filepath.Join(homeDir, "local", "workspaces", workspaceID, "cache", "repos"), nil
}

func resolveExistingDir(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		path = "."
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path for %q: %w", path, err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("stat %q: %w", absPath, err)
	}
	if !info.IsDir() {
		absPath = filepath.Dir(absPath)
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return "", fmt.Errorf("resolve symlinks for %q: %w", absPath, err)
	}
	return resolved, nil
}

func findAncestorWithMarker(startDir, marker string) (string, bool, error) {
	current := startDir
	for {
		markerPath := filepath.Join(current, marker)
		if _, err := os.Stat(markerPath); err == nil {
			return current, true, nil
		} else if !os.IsNotExist(err) {
			return "", false, fmt.Errorf("stat marker %q: %w", markerPath, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", false, nil
		}
		current = parent
	}
}

// defaultReposDir is the production wiring for ReposDir.
func defaultReposDir(root string) (string, error) {
	return resolveReposDir(os.Getenv, os.UserHomeDir, runtime.GOOS, root)
}
