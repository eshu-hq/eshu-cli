// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ciworkflow

import (
	"strings"
	"testing"
)

// headerPinMatches checks whether a pinned-actions table row's (action, sha)
// matches a uses: line's ref@sha (exact match for owner/repo actions, prefix
// match with trailing slash for reusable workflows like eshu-hq/.github/...).
func headerPinMatches(ref, usedSHA, rowName, rowSHA string) bool {
	if usedSHA != rowSHA {
		return false
	}
	return ref == rowName || strings.HasPrefix(ref, rowName+"/")
}

// checkHeaderPinsErrors validates that every commit named in the ci.yml header
// comments pairs the exact action name and SHA of a uses: line, and that every
// uses: line has a matching table row.
func checkHeaderPinsErrors(raw, text string) []string {
	var errs []string
	_, sha, _ := strings.Cut(reusablePin, "@")
	if !strings.Contains(raw, "pinned to commit\n# "+sha+" ") {
		errs = append(errs, "ci.yml lane-source comment does not name "+sha)
	}
	type pinRow struct{ name, sha string }
	var rows []pinRow
	for _, m := range headerPin.FindAllStringSubmatch(raw, -1) {
		rows = append(rows, pinRow{name: m[1], sha: m[2]})
	}
	type usedRef struct{ full, ref, sha string }
	var used []usedRef
	for _, m := range usesLine.FindAllStringSubmatch(text, -1) {
		ref, usedSHA, _ := strings.Cut(m[1], "@")
		used = append(used, usedRef{full: m[1], ref: ref, sha: usedSHA})
	}
	for _, row := range rows {
		matched := false
		for _, u := range used {
			if headerPinMatches(u.ref, u.sha, row.name, row.sha) {
				matched = true
				break
			}
		}
		if !matched {
			errs = append(errs, "ci.yml pinned-actions table lists "+row.name+"@"+row.sha+", which no uses line runs")
		}
	}
	for _, u := range used {
		matched := false
		for _, row := range rows {
			if headerPinMatches(u.ref, u.sha, row.name, row.sha) {
				matched = true
				break
			}
		}
		if !matched {
			errs = append(errs, "uses "+u.full+" is missing a matching (action, SHA) row in the ci.yml pinned-actions table")
		}
	}
	return errs
}

func TestCheckHeaderPinsRejectsPermutedOrMislabelledRows(t *testing.T) {
	t.Parallel()

	raw := readFile(t, ".github/workflows/ci.yml")
	text := stripComments(raw)
	if errs := checkHeaderPinsErrors(raw, text); len(errs) != 0 {
		t.Fatalf("real ci.yml failed checkHeaderPinsErrors: %v", errs)
	}

	const (
		checkoutSHA = "3d3c42e5aac5ba805825da76410c181273ba90b1"
		filterSHA   = "ceb8a2b8f2d89434be7ff52d3de7ec3738c5cc9d"
	)

	t.Run("swapped SHAs between two table rows", func(t *testing.T) {
		t.Parallel()
		swapped := strings.Replace(raw, "#   actions/checkout v7.0.1              "+checkoutSHA, "#   actions/checkout v7.0.1              "+filterSHA, 1)
		swapped = strings.Replace(swapped, "#   dorny/paths-filter v4.0.3            "+filterSHA, "#   dorny/paths-filter v4.0.3            "+checkoutSHA, 1)
		if swapped == raw {
			t.Fatal("mutation did not alter raw ci.yml")
		}
		if errs := checkHeaderPinsErrors(swapped, stripComments(swapped)); len(errs) == 0 {
			t.Fatal("expected checkHeaderPinsErrors to reject swapped action/SHA rows")
		}
	})

	t.Run("renamed action with intact SHA", func(t *testing.T) {
		t.Parallel()
		renamed := strings.Replace(raw, "#   actions/checkout v7.0.1", "#   actions/setup-node v7.0.1", 1)
		if renamed == raw {
			t.Fatal("mutation did not alter raw ci.yml")
		}
		if errs := checkHeaderPinsErrors(renamed, stripComments(renamed)); len(errs) == 0 {
			t.Fatal("expected checkHeaderPinsErrors to reject mislabelled action row")
		}
	})
}
