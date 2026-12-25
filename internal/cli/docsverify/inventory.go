// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var errInventoryLimitReached = errors.New("documentation file limit reached")

// Inventory is the bounded set of documents one verify run will check.
type Inventory struct {
	Documents []DocumentInput
	Truncated bool
}

// InventoryDocuments collects Markdown documents under opts.Path. A single file
// path is read directly; a directory is walked recursively skipping .git,
// node_modules, and vendor, bounded by opts.Limit and opts.MaxDocumentBytes.
func InventoryDocuments(opts VerifyOptions) (Inventory, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultMaxDocuments
	}
	maxBytes := opts.MaxDocumentBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxDocumentBytes
	}

	info, err := os.Stat(opts.Path)
	if err != nil {
		return Inventory{}, fmt.Errorf("stat documentation path: %w", err)
	}
	if !info.IsDir() {
		doc, err := readDocumentInput(opts.Path, maxBytes)
		if err != nil {
			return Inventory{}, err
		}
		return Inventory{Documents: []DocumentInput{doc}}, nil
	}
	documents := []DocumentInput{}
	err = filepath.WalkDir(opts.Path, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if len(documents) >= limit {
			return errInventoryLimitReached
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "vendor":
				return filepath.SkipDir
			default:
				return nil
			}
		}
		if !isDocumentationFile(path) {
			return nil
		}
		doc, err := readDocumentInput(path, maxBytes)
		if err != nil {
			return err
		}
		documents = append(documents, doc)
		if len(documents) >= limit {
			return errInventoryLimitReached
		}
		return nil
	})
	truncated := false
	if errors.Is(err, errInventoryLimitReached) {
		truncated = true
	} else if err != nil {
		return Inventory{}, fmt.Errorf("inventory documentation: %w", err)
	}
	sort.Slice(documents, func(i, j int) bool { return documents[i].Path < documents[j].Path })
	return Inventory{Documents: documents, Truncated: truncated}, nil
}

func readDocumentInput(path string, maxBytes int) (DocumentInput, error) {
	file, err := os.Open(path) // #nosec G304 -- documentation file discovered from the operator-supplied scan target
	if err != nil {
		return DocumentInput{}, fmt.Errorf("read documentation file %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	excerpt, revision, truncated, err := readBoundedDocument(file, maxBytes)
	if err != nil {
		return DocumentInput{}, fmt.Errorf("read documentation file %s: %w", path, err)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return DocumentInput{}, fmt.Errorf("resolve documentation path %s: %w", path, err)
	}
	return DocumentInput{
		Path:             filepath.Clean(path),
		SourceURI:        fileURI(absolute),
		RevisionID:       revision,
		Content:          string(excerpt),
		ContentTruncated: truncated,
	}, nil
}

func readBoundedDocument(reader io.Reader, maxBytes int) ([]byte, string, bool, error) {
	hash := sha256.New()
	limited, err := io.ReadAll(io.LimitReader(reader, int64(maxBytes)+1))
	if err != nil {
		return nil, "", false, err
	}
	if _, err := hash.Write(limited); err != nil {
		return nil, "", false, err
	}
	if _, err := io.Copy(hash, reader); err != nil {
		return nil, "", false, err
	}
	truncated := len(limited) > maxBytes
	if truncated {
		limited = limited[:maxBytes]
	}
	return limited, "sha256:" + hex.EncodeToString(hash.Sum(nil)), truncated, nil
}

func fileURI(absolute string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}).String()
}

func isDocumentationFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".mdx", ".markdown":
		return true
	default:
		return false
	}
}

const maxEnvReferenceBytes = 512 * 1024

// EnvironmentTruth reports the ESHU_ environment variable names documentation
// may claim: a built-in default set plus concrete names found in reachable
// environment reference pages (bounded per file).
func EnvironmentTruth(path string) []string {
	out := map[string]struct{}{}
	for _, name := range defaultEnvironmentTruth() {
		out[name] = struct{}{}
	}
	for _, candidate := range environmentReferenceCandidates(path) {
		content, err := readBoundedEnvFile(candidate, maxEnvReferenceBytes)
		if err != nil {
			continue
		}
		for _, name := range envVarPattern.FindAllString(string(content), -1) {
			out[name] = struct{}{}
		}
	}
	names := make([]string, 0, len(out))
	for name := range out {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func readBoundedEnvFile(path string, maxBytes int64) ([]byte, error) {
	file, err := os.Open(path) // #nosec G304 -- program-enumerated env reference pages under scan target
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return io.ReadAll(io.LimitReader(file, maxBytes))
}

func environmentReferenceCandidates(path string) []string {
	base := path
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		base = filepath.Dir(path)
	}
	candidates := []string{}
	seen := map[string]struct{}{}
	add := func(parts ...string) {
		candidate := filepath.Clean(filepath.Join(parts...))
		if _, ok := seen[candidate]; ok {
			return
		}
		seen[candidate] = struct{}{}
		candidates = append(candidates, candidate)
	}
	addPattern := func(parts ...string) {
		pattern := filepath.Clean(filepath.Join(parts...))
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return
		}
		for _, match := range matches {
			add(match)
		}
	}
	addReferenceSet := func(parts ...string) {
		dirParts := append([]string{}, parts...)
		add(append(dirParts, "environment-variables.md")...)
		addPattern(append(dirParts, "environment-*.md")...)
	}
	for current := filepath.Clean(base); ; current = filepath.Dir(current) {
		addReferenceSet(current, "reference")
		addReferenceSet(current, "docs", "public", "reference")
		addReferenceSet(current, "docs", "docs", "reference")
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	addReferenceSet("docs", "public", "reference")
	addReferenceSet("..", "docs", "public", "reference")
	addReferenceSet("docs", "docs", "reference")
	addReferenceSet("..", "docs", "docs", "reference")
	return candidates
}

func defaultEnvironmentTruth() []string {
	return []string{
		"ESHU_API_KEY",
		"ESHU_CONTENT_STORE_DSN",
		"ESHU_DOCS_TRUTH_FILE",
		"ESHU_FACT_STORE_DSN",
		"ESHU_GRAPH_BACKEND",
		"ESHU_HOME",
		"ESHU_POSTGRES_DSN",
		"ESHU_QUERY_PROFILE",
		"ESHU_REMOTE_TIMEOUT_SECONDS",
		"ESHU_SERVICE_URL",
	}
}
