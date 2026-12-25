// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package firstrunbench

// CriterionName identifies a single measured benchmark success criterion.
type CriterionName string

const (
	// CriterionFirstAnswer asserts a bounded query actually returned an answer.
	CriterionFirstAnswer CriterionName = "first_answer_returned"
	// CriterionTruthMetadata asserts the answer carries truth provenance.
	CriterionTruthMetadata CriterionName = "answer_has_truth_metadata"
	// CriterionRepoIndexed asserts indexing completed (not merely healthy).
	CriterionRepoIndexed CriterionName = "repository_indexed"
	// CriterionTimeToAnswer records the measured time to first answer.
	CriterionTimeToAnswer CriterionName = "time_to_first_answer"
)

// CriterionStatus is the outcome of evaluating one criterion.
type CriterionStatus string

const (
	// CriterionPass means the criterion was proven satisfied.
	CriterionPass CriterionStatus = "pass"
	// CriterionFail means the criterion was proven unsatisfied.
	CriterionFail CriterionStatus = "fail"
	// CriterionNotMeasured means the metric could not be derived in this
	// environment.
	CriterionNotMeasured CriterionStatus = "not_measured"
)

// Criterion is one scored row of a benchmark scorecard.
type Criterion struct {
	// Name identifies the success criterion.
	Name CriterionName `json:"name"`
	// Status is the evaluated outcome.
	Status CriterionStatus `json:"status"`
	// Detail is a short human-readable justification or measured value.
	Detail string `json:"detail,omitempty"`
	// Required marks criteria whose failure fails the whole benchmark.
	Required bool `json:"required"`
}

// Marker maps a criterion status to a stable ASCII marker.
func Marker(status CriterionStatus) string {
	switch status {
	case CriterionPass:
		return "[ok]"
	case CriterionFail:
		return "[!!]"
	case CriterionNotMeasured:
		return "[--]"
	default:
		return "[--]"
	}
}
