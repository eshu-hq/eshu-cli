// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	imageTruthMaxFiles     = 2000
	imageTruthMaxFileBytes = 512 * 1024
)

var errImageTruthLimitReached = errors.New("image truth file limit reached")

// LocalContainerImageResolver checks a documented container image reference
// against the workspace's own Dockerfiles and YAML/JSON/TOML manifests.
func LocalContainerImageResolver(verifyPath string) ContainerImageResolver {
	root, ok := TruthRoot(verifyPath)
	if !ok {
		return nil
	}
	var once sync.Once
	var refs map[string]struct{}
	var complete bool
	return func(_ DocumentInput, imageRef string) ContainerImageResolution {
		normalized := NormalizeContainerImageRefClaim(imageRef)
		if normalized == "" {
			return ContainerImageResolution{}
		}
		once.Do(func() {
			refs, complete = containerImageTruth(root)
		})
		if _, ok := refs[normalized]; ok {
			return ContainerImageResolution{Supported: true, Exists: true}
		}
		if !complete {
			return ContainerImageResolution{}
		}
		return ContainerImageResolution{Supported: true, Exists: false}
	}
}

func containerImageTruth(root string) (map[string]struct{}, bool) {
	refs := map[string]struct{}{}
	files := 0
	complete := true
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			complete = false
			return nil
		}
		if entry.IsDir() {
			if shouldSkipImageTruthDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isImageTruthFile(path) {
			return nil
		}
		files++
		if files > imageTruthMaxFiles {
			return errImageTruthLimitReached
		}
		imageRefs, ok := imageRefsFromFile(path)
		if !ok {
			complete = false
		}
		for _, imageRef := range imageRefs {
			refs[imageRef] = struct{}{}
		}
		return nil
	})
	if err != nil {
		complete = false
	}
	return refs, complete
}

func shouldSkipImageTruthDir(name string) bool {
	switch name {
	case ".git", ".worktrees", "node_modules", "vendor", "dist", "build", "site":
		return true
	default:
		return false
	}
}

func isImageTruthFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if base == "dockerfile" || strings.HasSuffix(base, ".dockerfile") {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".json", ".toml":
		return true
	default:
		return false
	}
}

func imageRefsFromFile(path string) ([]string, bool) {
	file, err := os.Open(path) // #nosec G304 -- local manifest file discovered under workspace root
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, imageTruthMaxFileBytes+1))
	if err != nil || len(content) > imageTruthMaxFileBytes {
		return nil, false
	}
	return ContainerImageRefsFromText(string(content)), true
}
