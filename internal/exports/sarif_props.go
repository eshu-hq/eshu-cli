// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package exports

import "time"

func reachabilityState(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.State
}

func reachabilityConfidence(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.Confidence
}

func reachabilitySource(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.Source
}

func reachabilityEvidence(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.Evidence
}

func reachabilityReason(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.Reason
}

func reachabilityLanguageMaturity(reachability *Reachability) string {
	if reachability == nil {
		return ""
	}
	return reachability.LanguageMaturity
}

func reachabilityMissingEvidence(reachability *Reachability) []string {
	if reachability == nil {
		return nil
	}
	return cloneStrings(reachability.MissingEvidence)
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func buildSARIFRemediation(remediation *Remediation) *sarifRemediationProps {
	if remediation == nil {
		return nil
	}
	props := &sarifRemediationProps{
		CurrentVersion:      remediation.CurrentVersion,
		VulnerableRange:     remediation.VulnerableRange,
		FixedVersionSource:  remediation.FixedVersionSource,
		MatchReason:         remediation.MatchReason,
		FirstPatchedVersion: remediation.FirstPatchedVersion,
		ManifestRange:       remediation.ManifestRange,
		ManifestAllowsFix:   remediation.ManifestAllowsFix,
		Confidence:          remediation.Confidence,
		Reason:              remediation.Reason,
		Direct:              remediation.Direct,
		MissingEvidence:     cloneStrings(remediation.MissingEvidence),
	}
	if props.CurrentVersion == "" && props.VulnerableRange == "" &&
		props.FixedVersionSource == "" && props.MatchReason == "" &&
		props.FirstPatchedVersion == "" && props.ManifestRange == "" &&
		props.ManifestAllowsFix == "" && props.Confidence == "" &&
		props.Reason == "" && props.Direct == nil &&
		len(props.MissingEvidence) == 0 {
		return nil
	}
	return props
}

func formatSARIFTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
