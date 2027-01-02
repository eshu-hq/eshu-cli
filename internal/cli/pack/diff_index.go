// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-sdk/rulepack/evaluator"
)

func indexIntents(side string, intents []evaluator.Intent) (map[string]IntentEntry, error) {
	indexed := make(map[string]IntentEntry, len(intents))
	for _, in := range intents {
		e := toIntentEntry(in)
		if _, dup := indexed[e.Key]; dup {
			return nil, fmt.Errorf("duplicate %s intent key %q", side, e.Key)
		}
		indexed[e.Key] = e
	}
	return indexed, nil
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
	if in.ID != "" {
		return encodeKeyPart(string(in.Kind)) + "|" + encodeKeyPart(in.ID)
	}
	parts := []string{encodeKeyPart(string(in.Kind))}
	if in.Label != "" {
		parts = append(parts, "label="+encodeKeyPart(in.Label))
	}
	if in.From != "" {
		parts = append(parts, "from="+encodeKeyPart(in.From))
	}
	if len(in.FromKeys) > 0 {
		parts = append(parts, "from_keys="+formatKV(in.FromKeys))
	}
	if in.To != "" {
		parts = append(parts, "to="+encodeKeyPart(in.To))
	}
	if len(in.ToKeys) > 0 {
		parts = append(parts, "to_keys="+formatKV(in.ToKeys))
	}
	if in.Kind == evaluator.IntentAdmissionDecision && in.DecisionID != "" {
		parts = append(parts, "decision="+encodeKeyPart(in.DecisionID))
	}
	return strings.Join(parts, "|")
}

var intentKeyReplacer = strings.NewReplacer(
	`\`, `\\`,
	`|`, `\|`,
	`=`, `\=`,
	`,`, `\,`,
)

func encodeKeyPart(v string) string {
	return intentKeyReplacer.Replace(v)
}

func formatKV(m map[string]string) string {
	keys := slices.Sorted(maps.Keys(m))
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, encodeKeyPart(k)+"="+encodeKeyPart(m[k]))
	}
	return strings.Join(pairs, ",")
}

func indexDecisions(side string, decisions []evaluator.Decision) (map[string]DecisionEntry, error) {
	indexed := make(map[string]DecisionEntry, len(decisions))
	for _, d := range decisions {
		e := toDecisionEntry(d)
		if _, dup := indexed[e.ID]; dup {
			return nil, fmt.Errorf("duplicate %s decision ID %q", side, e.ID)
		}
		indexed[e.ID] = e
	}
	return indexed, nil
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
