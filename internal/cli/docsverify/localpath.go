// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// NewLocalPathResolver builds the resolver that checks a documented
// repo-relative path against the workspace on disk. It returns nil when no
// workspace root can be resolved from verifyPath.
func NewLocalPathResolver(verifyPath string) LocalPathResolver {
	root, ok := TruthRoot(verifyPath)
	if !ok {
		return nil
	}
	return func(doc DocumentInput, normalizedPath string) LocalPathResolution {
		if strings.TrimSpace(normalizedPath) == "" {
			return LocalPathResolution{}
		}
		checked := false
		for _, base := range localPathBases(root, doc) {
			candidate, ok := safeJoinLocalPath(root, base, normalizedPath)
			if !ok {
				continue
			}
			if _, err := os.Stat(candidate); err == nil {
				return LocalPathResolution{Supported: true, Exists: true}
			} else if os.IsNotExist(err) {
				checked = true
			} else {
				return LocalPathResolution{}
			}
		}
		if !checked {
			return LocalPathResolution{}
		}
		return LocalPathResolution{Supported: true, Exists: false}
	}
}

// TruthRoot resolves the canonical workspace root starting at verifyPath,
// preferring the nearest ancestor containing .eshu.yaml, then .git, then the
// starting directory itself.
func TruthRoot(verifyPath string) (string, bool) {
	start := strings.TrimSpace(verifyPath)
	if start == "" {
		start = "."
	}
	startDir, err := resolveExistingDir(start)
	if err != nil {
		return "", false
	}
	if root, ok := findAncestorWithMarker(startDir, ".eshu.yaml"); ok {
		return root, true
	}
	if root, ok := findAncestorWithMarker(startDir, ".git"); ok {
		return root, true
	}
	return startDir, true
}

func resolveExistingDir(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		absPath = filepath.Dir(absPath)
	}
	return filepath.EvalSymlinks(absPath)
}

func findAncestorWithMarker(startDir, marker string) (string, bool) {
	current := startDir
	for {
		if _, err := os.Stat(filepath.Join(current, marker)); err == nil {
			return current, true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", false
		}
		current = parent
	}
}

func localPathBases(root string, doc DocumentInput) []string {
	bases := []string{root}
	if docPath := filePathFromURI(doc.SourceURI); docPath != "" {
		bases = append(bases, resolvedDir(filepath.Dir(docPath)))
	} else if strings.TrimSpace(doc.Path) != "" {
		bases = append(bases, resolvedDir(filepath.Dir(doc.Path)))
	}
	return bases
}

func resolvedDir(dir string) string {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	return resolved
}

func filePathFromURI(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "file" {
		return ""
	}
	return parsed.Path
}

func safeJoinLocalPath(root string, base string, normalizedPath string) (string, bool) {
	if filepath.IsAbs(normalizedPath) {
		return "", false
	}
	candidate := filepath.Clean(filepath.Join(base, filepath.FromSlash(normalizedPath)))
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return candidate, true
}
