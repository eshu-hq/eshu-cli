// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	terraformTruthMaxFiles     = 2000
	terraformTruthMaxFileBytes = 512 * 1024
)

var errTerraformTruthLimitReached = errors.New("terraform truth file limit reached")

// NewTerraformAddressResolver checks a documented Terraform address against
// the workspace's .tf and .tf.json files using pure-stdlib parsing.
func NewTerraformAddressResolver(verifyPath string) TerraformAddressResolver {
	root, ok := TruthRoot(verifyPath)
	if !ok {
		return nil
	}
	var once sync.Once
	var addresses map[string]struct{}
	var complete bool
	return func(_ DocumentInput, address string) TerraformAddressResolution {
		normalized := NormalizeTerraformAddressClaim(address)
		if normalized == "" {
			return TerraformAddressResolution{}
		}
		once.Do(func() {
			addresses, complete = terraformAddressTruth(root)
		})
		if _, ok := addresses[normalized]; ok {
			return TerraformAddressResolution{Supported: true, Exists: true}
		}
		if !complete {
			return TerraformAddressResolution{}
		}
		return TerraformAddressResolution{Supported: true, Exists: false}
	}
}

func terraformAddressTruth(root string) (map[string]struct{}, bool) {
	addresses := map[string]struct{}{}
	files := 0
	complete := true
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			complete = false
			return nil
		}
		if entry.IsDir() {
			if shouldSkipTerraformTruthDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isTerraformTruthFile(path) {
			return nil
		}
		files++
		if files > terraformTruthMaxFiles {
			return errTerraformTruthLimitReached
		}
		fileAddresses, ok := terraformAddressesFromFile(path)
		if !ok {
			complete = false
		}
		for _, address := range fileAddresses {
			addresses[address] = struct{}{}
		}
		return nil
	})
	if err != nil {
		complete = false
	}
	return addresses, complete
}

func shouldSkipTerraformTruthDir(name string) bool {
	switch name {
	case ".git", ".terraform", ".worktrees", "node_modules", "vendor", "dist", "build", "site":
		return true
	default:
		return false
	}
}

func isTerraformTruthFile(path string) bool {
	lower := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(lower, ".tf") || strings.HasSuffix(lower, ".tf.json")
}

func terraformAddressesFromFile(path string) ([]string, bool) {
	file, err := os.Open(path) // #nosec G304 -- local Terraform file discovered under workspace root
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, terraformTruthMaxFileBytes+1))
	if err != nil || len(content) > terraformTruthMaxFileBytes {
		return nil, false
	}
	if strings.HasSuffix(strings.ToLower(path), ".tf.json") {
		return parseTerraformJSONAddresses(content)
	}
	return parseTerraformHCLAddresses(string(content))
}

func parseTerraformJSONAddresses(content []byte) ([]string, bool) {
	var raw map[string]any
	if err := json.Unmarshal(content, &raw); err != nil {
		return nil, false
	}
	addresses := []string{}
	collectTypedBlocks := func(key, prefix string) {
		val, ok := raw[key]
		if !ok {
			return
		}
		for _, blockMap := range asObjectMaps(val) {
			for resType, instances := range blockMap {
				for _, instMap := range asObjectMaps(instances) {
					for name := range instMap {
						addresses = append(addresses, prefix+resType+"."+name)
					}
				}
			}
		}
	}
	collectTypedBlocks("resource", "")
	collectTypedBlocks("data", "data.")
	if modVal, ok := raw["module"]; ok {
		for _, modMap := range asObjectMaps(modVal) {
			for name := range modMap {
				addresses = append(addresses, "module."+name)
			}
		}
	}
	return addresses, true
}

func asObjectMaps(v any) []map[string]any {
	switch typed := v.(type) {
	case map[string]any:
		return []map[string]any{typed}
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

// parseTerraformHCLAddresses performs a bounded, pure-stdlib scan of HCL2
// top-level resource, data, and module blocks. Unclosed quotes, comments,
// heredocs, or braces return ok=false so malformed HCL marks the workspace
// scan incomplete rather than producing false contradictions.
func parseTerraformHCLAddresses(src string) ([]string, bool) {
	addresses := []string{}
	header := []string{}
	braceDepth := 0
	inTopLevelAttr := false
	n := len(src)

	for i := 0; i < n; {
		ch := src[i]
		if ch == '\n' {
			if braceDepth == 0 {
				inTopLevelAttr = false
			}
			i++
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' {
			i++
			continue
		}
		if ch == '#' || (ch == '/' && i+1 < n && src[i+1] == '/') {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < n && src[i+1] == '*' {
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, false
			}
			i += 2 + end + 2
			continue
		}
		if ch == '<' && i+1 < n && src[i+1] == '<' {
			next, ok := skipHCLHeredoc(src, i)
			if !ok {
				return nil, false
			}
			i = next
			continue
		}
		if ch == '"' {
			val, next, ok := readHCLString(src, i)
			if !ok {
				return nil, false
			}
			if braceDepth == 0 && !inTopLevelAttr {
				header = append(header, val)
			}
			i = next
			continue
		}
		if ch == '{' {
			if braceDepth == 0 {
				if !inTopLevelAttr {
					if addr := hclHeaderAddress(header); addr != "" {
						addresses = append(addresses, addr)
					}
				}
				header = header[:0]
				inTopLevelAttr = false
			}
			braceDepth++
			i++
			continue
		}
		if ch == '}' {
			braceDepth--
			if braceDepth < 0 {
				return nil, false
			}
			if braceDepth == 0 {
				header = header[:0]
				inTopLevelAttr = false
			}
			i++
			continue
		}
		if ch == '=' {
			if braceDepth == 0 {
				header = header[:0]
				inTopLevelAttr = true
			}
			i++
			continue
		}
		if isHCLIdentStart(ch) {
			start := i
			i++
			for i < n && isHCLIdentPart(src[i]) {
				i++
			}
			if braceDepth == 0 && !inTopLevelAttr {
				header = append(header, src[start:i])
			}
			continue
		}
		i++
	}
	if braceDepth != 0 {
		return nil, false
	}
	return addresses, true
}

func hclHeaderAddress(header []string) string {
	if len(header) == 3 && header[0] == "resource" {
		return header[1] + "." + header[2]
	}
	if len(header) == 3 && header[0] == "data" {
		return "data." + header[1] + "." + header[2]
	}
	if len(header) == 2 && header[0] == "module" {
		return "module." + header[1]
	}
	return ""
}

func readHCLString(src string, start int) (string, int, bool) {
	var b strings.Builder
	n := len(src)
	interpDepth := 0
	for i := start + 1; i < n; i++ {
		ch := src[i]
		if interpDepth > 0 {
			switch ch {
			case '{':
				interpDepth++
			case '}':
				interpDepth--
			}
			continue
		}
		if ch == '\\' {
			if i+1 >= n {
				return "", 0, false
			}
			i++
			b.WriteByte(src[i])
			continue
		}
		if (ch == '$' || ch == '%') && i+1 < n && src[i+1] == '{' {
			interpDepth = 1
			i++
			continue
		}
		if ch == '"' {
			return b.String(), i + 1, true
		}
		if ch == '\n' {
			return "", 0, false
		}
		b.WriteByte(ch)
	}
	return "", 0, false
}

func skipHCLHeredoc(src string, start int) (int, bool) {
	n := len(src)
	i := start + 2
	indented := false
	if i < n && src[i] == '-' {
		indented = true
		i++
	}
	markerStart := i
	for i < n && src[i] != '\n' && src[i] != '\r' {
		i++
	}
	marker := strings.TrimSpace(src[markerStart:i])
	if marker == "" || i >= n {
		return 0, false
	}
	if src[i] == '\r' {
		i++
	}
	if i < n && src[i] == '\n' {
		i++
	}
	for i < n {
		lineStart := i
		for i < n && src[i] != '\n' {
			i++
		}
		line := strings.TrimSuffix(src[lineStart:i], "\r")
		if indented {
			line = strings.TrimLeft(line, " \t")
		}
		if i < n && src[i] == '\n' {
			i++
		}
		if line == marker {
			return i, true
		}
	}
	return 0, false
}

func isHCLIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isHCLIdentPart(ch byte) bool {
	return isHCLIdentStart(ch) || (ch >= '0' && ch <= '9') || ch == '-'
}
