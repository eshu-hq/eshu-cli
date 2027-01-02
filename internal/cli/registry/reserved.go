// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"fmt"
	"strings"
	"sync"

	"github.com/eshu-hq/eshu-cli/specs"
	"gopkg.in/yaml.v3"
)

type factKindRegistryDoc struct {
	Families map[string]struct {
		Kinds []string `yaml:"kinds"`
	} `yaml:"families"`
}

var (
	reservedFactKindsOnce sync.Once
	reservedFactKindSet   map[string]struct{}
	reservedFactKindsErr  error
)

func parseReservedFactKinds(raw []byte) (map[string]struct{}, error) {
	var doc factKindRegistryDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse embedded fact-kind registry: %w", err)
	}
	kinds := make(map[string]struct{})
	for _, family := range doc.Families {
		for _, kind := range family.Kinds {
			trimmed := strings.TrimSpace(kind)
			if trimmed != "" {
				kinds[trimmed] = struct{}{}
			}
		}
	}
	if len(kinds) == 0 {
		return nil, fmt.Errorf("embedded fact-kind registry contains no core fact kinds")
	}
	return kinds, nil
}

func loadReservedFactKinds() (map[string]struct{}, error) {
	reservedFactKindsOnce.Do(func() {
		reservedFactKindSet, reservedFactKindsErr = parseReservedFactKinds(specs.FactKindRegistryYAML)
	})
	return reservedFactKindSet, reservedFactKindsErr
}

func isCoreFactKind(kind string) bool {
	trimmed := strings.TrimSpace(kind)
	if trimmed == "" {
		return false
	}
	kinds, err := loadReservedFactKinds()
	if err != nil {
		return false
	}
	_, ok := kinds[trimmed]
	return ok
}
