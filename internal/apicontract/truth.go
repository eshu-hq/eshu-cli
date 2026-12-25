// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package apicontract

// TruthLevel describes how directly evidence supports an answer.
type TruthLevel string

// Truth levels form the ordered evidence-authority scale.
const (
	// TruthLevelExact means authoritative evidence directly supports the answer.
	TruthLevelExact   TruthLevel = "exact"
	TruthLevelDerived TruthLevel = "derived"
	// TruthLevelPartial means a bounded read stopped at its work budget before
	// it could prove the answer complete.
	TruthLevelPartial  TruthLevel = "partial"
	TruthLevelFallback TruthLevel = "fallback"
)

// AnswerTruthClass is the prompt-facing classification of an answer's truth.
type AnswerTruthClass string

const (
	// AnswerTruthDeterministic marks authoritative graph truth: an exact
	// TruthLevel with an authoritative_graph basis.
	AnswerTruthDeterministic AnswerTruthClass = "deterministic"
	// AnswerTruthDerived marks a deterministic result computed from indexed
	// entities, content, or relational state rather than authoritative graph
	// topology.
	AnswerTruthDerived AnswerTruthClass = "derived"
	// AnswerTruthFallback marks an exploratory result that is useful but not
	// authoritative for the capability.
	AnswerTruthFallback AnswerTruthClass = "fallback"
	// AnswerTruthSemanticObservation marks durable semantic truth from facts
	// rather than graph topology.
	AnswerTruthSemanticObservation AnswerTruthClass = "semantic_observation"
	// AnswerTruthCodeHint marks a content-index or search signal: a hint, not a
	// verified relationship.
	AnswerTruthCodeHint AnswerTruthClass = "code_hint"
	// AnswerTruthUnsupported marks an answer with no truth to classify.
	AnswerTruthUnsupported AnswerTruthClass = "unsupported"
)
