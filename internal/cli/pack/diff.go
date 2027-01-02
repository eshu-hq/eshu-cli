// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-sdk/rulepack"
	"github.com/eshu-hq/eshu-sdk/rulepack/evaluator"
	"gopkg.in/yaml.v3"
)

// OfflineDiffOptions configures offline fact-fixture evaluation diffing.
type OfflineDiffOptions struct {
	PackPath     string
	BaselinePath string
	FactsPath    string
}

// FactInput is the YAML/JSON schema accepted by `--facts <file>`.
type FactInput struct {
	ID             string         `yaml:"id" json:"id"`
	Kind           string         `yaml:"kind" json:"kind"`
	ScopeID        string         `yaml:"scope_id" json:"scope_id"`
	Attributes     map[string]any `yaml:"attributes,omitempty" json:"attributes,omitempty"`
	Stale          bool           `yaml:"stale,omitempty" json:"stale,omitempty"`
	TruthLevel     string         `yaml:"truth_level,omitempty" json:"truth_level,omitempty"`
	SourceOrderKey string         `yaml:"source_order_key,omitempty" json:"source_order_key,omitempty"`
	Tombstone      bool           `yaml:"tombstone,omitempty" json:"tombstone,omitempty"`
}

// PackSummary describes one evaluated pack in a diff report.
type PackSummary struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Digest    string `json:"digest"`
	Decisions int    `json:"decisions"`
	Intents   int    `json:"intents"`
}

// DiffSummary holds deterministic added/removed/changed/unchanged counts.
type DiffSummary struct {
	AddedIntents       int `json:"added_intents"`
	RemovedIntents     int `json:"removed_intents"`
	ChangedIntents     int `json:"changed_intents"`
	UnchangedIntents   int `json:"unchanged_intents"`
	AddedDecisions     int `json:"added_decisions"`
	RemovedDecisions   int `json:"removed_decisions"`
	ChangedDecisions   int `json:"changed_decisions"`
	UnchangedDecisions int `json:"unchanged_decisions"`
}

// IntentEntry is the deterministic JSON projection of one evaluator.Intent.
type IntentEntry struct {
	Key            string              `json:"key"`
	Kind           string              `json:"kind"`
	ID             string              `json:"id,omitempty"`
	Label          string              `json:"label,omitempty"`
	From           string              `json:"from,omitempty"`
	FromKeys       map[string]string   `json:"from_keys,omitempty"`
	To             string              `json:"to,omitempty"`
	ToKeys         map[string]string   `json:"to_keys,omitempty"`
	Properties     map[string]string   `json:"properties,omitempty"`
	ListProperties map[string][]string `json:"list_properties,omitempty"`
	State          string              `json:"state,omitempty"`
	TruthLevel     string              `json:"truth_level,omitempty"`
	RetractionKey  string              `json:"retraction_key,omitempty"`
	MatchedRules   []string            `json:"matched_rules,omitempty"`
}

// IntentChange records a before/after pair for one modified intent key.
type IntentChange struct {
	Key    string      `json:"key"`
	Before IntentEntry `json:"before"`
	After  IntentEntry `json:"after"`
}

// IntentDiff groups added, removed, and changed intents.
type IntentDiff struct {
	Added   []IntentEntry  `json:"added"`
	Removed []IntentEntry  `json:"removed"`
	Changed []IntentChange `json:"changed"`
}

// DecisionEntry is the deterministic JSON projection of one evaluator.Decision.
type DecisionEntry struct {
	ID            string            `json:"id"`
	Rule          string            `json:"rule"`
	State         string            `json:"state"`
	Reason        string            `json:"reason,omitempty"`
	Confidence    float64           `json:"confidence"`
	Key           string            `json:"key,omitempty"`
	LeftFactID    string            `json:"left_fact_id,omitempty"`
	RightFactID   string            `json:"right_fact_id,omitempty"`
	TruthLevel    string            `json:"truth_level,omitempty"`
	TruthClamped  bool              `json:"truth_clamped,omitempty"`
	RetractionKey string            `json:"retraction_key,omitempty"`
	MatchedRules  []string          `json:"matched_rules,omitempty"`
	CompetingWith []string          `json:"competing_with,omitempty"`
	Explanation   map[string]string `json:"explanation,omitempty"`
}

// DecisionChange records a before/after pair for one modified decision ID.
type DecisionChange struct {
	ID     string        `json:"id"`
	Before DecisionEntry `json:"before"`
	After  DecisionEntry `json:"after"`
}

// DecisionDiff groups added, removed, and changed decisions.
type DecisionDiff struct {
	Added   []DecisionEntry  `json:"added"`
	Removed []DecisionEntry  `json:"removed"`
	Changed []DecisionChange `json:"changed"`
}

// DiffReport is the deterministic output of an offline pack diff.
type DiffReport struct {
	Mode      string       `json:"mode"`
	Facts     int          `json:"facts"`
	Candidate PackSummary  `json:"candidate"`
	Baseline  *PackSummary `json:"baseline,omitempty"`
	Summary   DiffSummary  `json:"summary"`
	Intents   IntentDiff   `json:"intents"`
	Decisions DecisionDiff `json:"decisions"`
}

// DiffOffline evaluates candidate (and optional baseline) packs against a local
// fact fixture file and computes a deterministic diff.
func DiffOffline(opts OfflineDiffOptions) (DiffReport, error) {
	facts, err := LoadFactsFile(opts.FactsPath)
	if err != nil {
		return DiffReport{}, err
	}
	candPack, err := decodePackFile(opts.PackPath)
	if err != nil {
		return DiffReport{}, fmt.Errorf("candidate pack: %w", err)
	}
	candRes, err := evaluator.Evaluate(candPack, facts)
	if err != nil {
		return DiffReport{}, fmt.Errorf("evaluate candidate pack: %w", err)
	}

	var baseRes evaluator.Result
	var baseSummary *PackSummary
	if basePath := strings.TrimSpace(opts.BaselinePath); basePath != "" {
		basePack, baseErr := decodePackFile(basePath)
		if baseErr != nil {
			return DiffReport{}, fmt.Errorf("baseline pack: %w", baseErr)
		}
		baseRes, baseErr = evaluator.Evaluate(basePack, facts)
		if baseErr != nil {
			return DiffReport{}, fmt.Errorf("evaluate baseline pack: %w", baseErr)
		}
		baseSummary = &PackSummary{
			Name:      baseRes.PackName,
			Version:   baseRes.PackVersion,
			Digest:    baseRes.PackDigest,
			Decisions: len(baseRes.Decisions),
			Intents:   len(baseRes.Intents),
		}
	}

	intentDiff, unchangedIntents := diffIntents(baseRes.Intents, candRes.Intents)
	decisionDiff, unchangedDecisions := diffDecisions(baseRes.Decisions, candRes.Decisions)

	return DiffReport{
		Mode:  "offline",
		Facts: len(facts),
		Candidate: PackSummary{
			Name:      candRes.PackName,
			Version:   candRes.PackVersion,
			Digest:    candRes.PackDigest,
			Decisions: len(candRes.Decisions),
			Intents:   len(candRes.Intents),
		},
		Baseline: baseSummary,
		Summary: DiffSummary{
			AddedIntents:       len(intentDiff.Added),
			RemovedIntents:     len(intentDiff.Removed),
			ChangedIntents:     len(intentDiff.Changed),
			UnchangedIntents:   unchangedIntents,
			AddedDecisions:     len(decisionDiff.Added),
			RemovedDecisions:   len(decisionDiff.Removed),
			ChangedDecisions:   len(decisionDiff.Changed),
			UnchangedDecisions: unchangedDecisions,
		},
		Intents:   intentDiff,
		Decisions: decisionDiff,
	}, nil
}

// LoadFactsFile loads evaluator facts from a YAML or JSON file containing
// either a top-level list of facts or an object with a `facts` list field.
func LoadFactsFile(path string) ([]evaluator.Fact, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- operator-supplied local facts file
	if err != nil {
		return nil, fmt.Errorf("read facts file %s: %w", path, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("facts file %s is empty", path)
	}

	var inputs []FactInput
	switch trimmed[0] {
	case '[':
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&inputs); err != nil {
			return nil, fmt.Errorf("decode facts JSON array %s: %w", path, err)
		}
	case '{':
		var wrap struct {
			Facts []FactInput `json:"facts"`
		}
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&wrap); err != nil {
			return nil, fmt.Errorf("decode facts JSON object %s: %w", path, err)
		}
		inputs = wrap.Facts
	default:
		var root yaml.Node
		if err := yaml.Unmarshal(trimmed, &root); err != nil {
			return nil, fmt.Errorf("decode facts YAML %s: %w", path, err)
		}
		if root.Kind == yaml.DocumentNode && len(root.Content) > 0 && root.Content[0].Kind == yaml.MappingNode {
			var wrap struct {
				Facts []FactInput `yaml:"facts"`
			}
			dec := yaml.NewDecoder(bytes.NewReader(trimmed))
			dec.KnownFields(true)
			if err := dec.Decode(&wrap); err != nil {
				return nil, fmt.Errorf("decode facts YAML object %s: %w", path, err)
			}
			inputs = wrap.Facts
		} else {
			dec := yaml.NewDecoder(bytes.NewReader(trimmed))
			dec.KnownFields(true)
			if err := dec.Decode(&inputs); err != nil {
				return nil, fmt.Errorf("decode facts YAML list %s: %w", path, err)
			}
		}
	}

	facts := make([]evaluator.Fact, 0, len(inputs))
	for _, f := range inputs {
		if f.Tombstone {
			continue
		}
		facts = append(facts, evaluator.Fact{
			ID:             f.ID,
			Kind:           f.Kind,
			ScopeID:        f.ScopeID,
			Attributes:     f.Attributes,
			Stale:          f.Stale,
			TruthLevel:     rulepack.TruthLevel(f.TruthLevel),
			SourceOrderKey: f.SourceOrderKey,
		})
	}
	return facts, nil
}

func decodePackFile(path string) (rulepack.Pack, error) {
	_, p, err := readAndDecodePackFile(path)
	return p, err
}

func readAndDecodePackFile(path string) ([]byte, rulepack.Pack, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- operator-supplied local pack path
	if err != nil {
		return nil, rulepack.Pack{}, fmt.Errorf("read %s: %w", path, err)
	}
	p, err := rulepack.Decode(raw)
	if err != nil {
		return nil, rulepack.Pack{}, err
	}
	return raw, p, nil
}

func diffIntents(before, after []evaluator.Intent) (IntentDiff, int) {
	beforeMap := make(map[string]IntentEntry, len(before))
	for _, in := range before {
		e := toIntentEntry(in)
		beforeMap[e.Key] = e
	}
	afterMap := make(map[string]IntentEntry, len(after))
	for _, in := range after {
		e := toIntentEntry(in)
		afterMap[e.Key] = e
	}

	diff := IntentDiff{
		Added:   []IntentEntry{},
		Removed: []IntentEntry{},
		Changed: []IntentChange{},
	}
	unchanged := 0

	for _, key := range slices.Sorted(maps.Keys(afterMap)) {
		afterEntry := afterMap[key]
		beforeEntry, existed := beforeMap[key]
		if !existed {
			diff.Added = append(diff.Added, afterEntry)
			continue
		}
		if reflect.DeepEqual(beforeEntry, afterEntry) {
			unchanged++
		} else {
			diff.Changed = append(diff.Changed, IntentChange{
				Key:    key,
				Before: beforeEntry,
				After:  afterEntry,
			})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(beforeMap)) {
		if _, exists := afterMap[key]; !exists {
			diff.Removed = append(diff.Removed, beforeMap[key])
		}
	}
	return diff, unchanged
}

func toIntentEntry(in evaluator.Intent) IntentEntry {
	return IntentEntry{
		Key:            intentKey(in),
		Kind:           string(in.Kind),
		ID:             in.ID,
		Label:          in.Label,
		From:           in.From,
		FromKeys:       cloneStringMap(in.FromKeys),
		To:             in.To,
		ToKeys:         cloneStringMap(in.ToKeys),
		Properties:     cloneStringMap(in.Properties),
		ListProperties: cloneStringSliceMap(in.ListProperties),
		State:          string(in.State),
		TruthLevel:     string(in.TruthLevel),
		RetractionKey:  in.RetractionKey,
		MatchedRules:   slices.Clone(in.MatchedRules),
	}
}

func intentKey(in evaluator.Intent) string {
	parts := []string{string(in.Kind)}
	if in.Label != "" {
		parts = append(parts, "label="+in.Label)
	}
	if in.ID != "" {
		parts = append(parts, "id="+in.ID)
	}
	if in.From != "" {
		parts = append(parts, "from="+in.From)
	}
	if len(in.FromKeys) > 0 {
		parts = append(parts, "from_keys="+formatKV(in.FromKeys))
	}
	if in.To != "" {
		parts = append(parts, "to="+in.To)
	}
	if len(in.ToKeys) > 0 {
		parts = append(parts, "to_keys="+formatKV(in.ToKeys))
	}
	if in.Kind == evaluator.IntentAdmissionDecision && in.ID == "" && in.DecisionID != "" {
		parts = append(parts, "decision="+in.DecisionID)
	}
	return strings.Join(parts, "|")
}

func formatKV(m map[string]string) string {
	keys := slices.Sorted(maps.Keys(m))
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+m[k])
	}
	return strings.Join(pairs, ",")
}

func diffDecisions(before, after []evaluator.Decision) (DecisionDiff, int) {
	beforeMap := make(map[string]DecisionEntry, len(before))
	for _, d := range before {
		e := toDecisionEntry(d)
		beforeMap[e.ID] = e
	}
	afterMap := make(map[string]DecisionEntry, len(after))
	for _, d := range after {
		e := toDecisionEntry(d)
		afterMap[e.ID] = e
	}

	diff := DecisionDiff{
		Added:   []DecisionEntry{},
		Removed: []DecisionEntry{},
		Changed: []DecisionChange{},
	}
	unchanged := 0

	for _, id := range slices.Sorted(maps.Keys(afterMap)) {
		afterEntry := afterMap[id]
		beforeEntry, existed := beforeMap[id]
		if !existed {
			diff.Added = append(diff.Added, afterEntry)
			continue
		}
		if reflect.DeepEqual(beforeEntry, afterEntry) {
			unchanged++
		} else {
			diff.Changed = append(diff.Changed, DecisionChange{
				ID:     id,
				Before: beforeEntry,
				After:  afterEntry,
			})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(beforeMap)) {
		if _, exists := afterMap[id]; !exists {
			diff.Removed = append(diff.Removed, beforeMap[id])
		}
	}
	return diff, unchanged
}

func toDecisionEntry(d evaluator.Decision) DecisionEntry {
	competing := slices.Clone(d.CompetingWith)
	sort.Strings(competing)
	return DecisionEntry{
		ID:            d.ID,
		Rule:          d.Rule,
		State:         string(d.State),
		Reason:        d.Reason,
		Confidence:    d.Confidence,
		Key:           d.Key,
		LeftFactID:    d.LeftFactID,
		RightFactID:   d.RightFactID,
		TruthLevel:    string(d.TruthLevel),
		TruthClamped:  d.TruthClamped,
		RetractionKey: d.RetractionKey,
		MatchedRules:  slices.Clone(d.MatchedRules),
		CompetingWith: competing,
		Explanation:   cloneStringMap(d.Explanation),
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	maps.Copy(out, in)
	return out
}

func cloneStringSliceMap(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = slices.Clone(v)
	}
	return out
}
