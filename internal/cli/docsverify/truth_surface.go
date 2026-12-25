// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-cli/specs"
)

// TruthSurfaceSchemaVersion is the only schema_version accepted by LoadTruthSurface.
const TruthSurfaceSchemaVersion = "docs-truth-surface.v1"

// CommandTruth describes one supported Eshu CLI command path.
type CommandTruth struct {
	Path       []string `json:"path"`
	AllowsArgs bool     `json:"allows_args"`
}

// HTTPEndpointTruth describes one supported HTTP endpoint.
type HTTPEndpointTruth struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// TruthSurface is the published snapshot of core CLI commands and HTTP
// endpoints shipped in specs/docs-truth-surface.v1.json.
type TruthSurface struct {
	SchemaVersion string              `json:"schema_version"`
	CoreCommands  []CommandTruth      `json:"core_commands"`
	HTTPEndpoints []HTTPEndpointTruth `json:"http_endpoints"`
}

// LoadTruthSurface reads and validates the docs truth surface. When
// overridePath is non-empty it is read from disk; otherwise the embedded
// specs/docs-truth-surface.v1.json snapshot is parsed.
func LoadTruthSurface(overridePath string) (TruthSurface, error) {
	var raw []byte
	source := "embedded specs/docs-truth-surface.v1.json"
	if trimmed := strings.TrimSpace(overridePath); trimmed != "" {
		source = trimmed
		data, err := os.ReadFile(trimmed) // #nosec G304 -- operator-supplied --truth-file / ESHU_DOCS_TRUTH_FILE path
		if err != nil {
			return TruthSurface{}, fmt.Errorf("read truth surface %s: %w", trimmed, err)
		}
		raw = data
	} else {
		raw = specs.DocsTruthSurfaceJSON
	}

	var surface TruthSurface
	if err := json.Unmarshal(raw, &surface); err != nil {
		return TruthSurface{}, fmt.Errorf("parse truth surface %s: %w", source, err)
	}
	if err := validateTruthSurface(surface, source); err != nil {
		return TruthSurface{}, err
	}
	return surface, nil
}

func validateTruthSurface(surface TruthSurface, source string) error {
	if surface.SchemaVersion != TruthSurfaceSchemaVersion {
		return fmt.Errorf("truth surface %s: unsupported schema_version %q (want %q)", source, surface.SchemaVersion, TruthSurfaceSchemaVersion)
	}
	if len(surface.CoreCommands) == 0 {
		return fmt.Errorf("truth surface %s: core_commands must be non-empty", source)
	}
	if len(surface.HTTPEndpoints) == 0 {
		return fmt.Errorf("truth surface %s: http_endpoints must be non-empty", source)
	}
	for i, cmd := range surface.CoreCommands {
		if commandKey(cmd.Path) == "" {
			return fmt.Errorf("truth surface %s: core_commands[%d] has empty path", source, i)
		}
	}
	for i, ep := range surface.HTTPEndpoints {
		if strings.TrimSpace(ep.Method) == "" || strings.TrimSpace(ep.Path) == "" {
			return fmt.Errorf("truth surface %s: http_endpoints[%d] must declare method and path", source, i)
		}
	}
	return nil
}

// MergeCommands combines command truth slices (for example core_commands from
// docs-truth-surface.v1.json and visible commands walked from the CLI's Cobra
// tree). Duplicate command paths are deduplicated and AllowsArgs is OR-ed so
// either surface declaring positional arguments permits documented arguments.
func MergeCommands(groups ...[]CommandTruth) []CommandTruth {
	merged := map[string]CommandTruth{}
	for _, group := range groups {
		for _, cmd := range group {
			key := commandKey(cmd.Path)
			if key == "" {
				continue
			}
			existing, ok := merged[key]
			if !ok {
				merged[key] = CommandTruth{
					Path:       strings.Fields(key),
					AllowsArgs: cmd.AllowsArgs,
				}
				continue
			}
			existing.AllowsArgs = existing.AllowsArgs || cmd.AllowsArgs
			merged[key] = existing
		}
	}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]CommandTruth, 0, len(keys))
	for _, k := range keys {
		out = append(out, merged[k])
	}
	return out
}
