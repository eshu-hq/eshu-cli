// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ciworkflow

import (
	"regexp"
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
	shaWordRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(sha) + `\b`)
	foundLaneSource := false
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") || headerPin.MatchString(line) {
			continue
		}
		if shaWordRe.MatchString(line) {
			foundLaneSource = true
			break
		}
	}
	if !foundLaneSource {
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

	matches := headerPin.FindAllStringSubmatch(raw, -1)
	if len(matches) < 2 {
		t.Fatalf("expected at least 2 header pin rows in ci.yml, got %d", len(matches))
	}
	row0Line, row0Name, row0SHA := matches[0][0], matches[0][1], matches[0][2]
	row1Line, _, row1SHA := matches[1][0], matches[1][1], matches[1][2]

	t.Run("swapped SHAs between two table rows", func(t *testing.T) {
		t.Parallel()
		swappedRow0 := strings.Replace(row0Line, row0SHA, row1SHA, 1)
		swappedRow1 := strings.Replace(row1Line, row1SHA, row0SHA, 1)
		swapped := strings.Replace(raw, row0Line, swappedRow0, 1)
		swapped = strings.Replace(swapped, row1Line, swappedRow1, 1)
		if swapped == raw {
			t.Fatal("mutation did not alter raw ci.yml")
		}
		if errs := checkHeaderPinsErrors(swapped, stripComments(swapped)); len(errs) == 0 {
			t.Fatal("expected checkHeaderPinsErrors to reject swapped action/SHA rows")
		}
	})

	t.Run("renamed action with intact SHA", func(t *testing.T) {
		t.Parallel()
		renamedRow0 := strings.Replace(row0Line, row0Name, "actions/setup-node", 1)
		renamed := strings.Replace(raw, row0Line, renamedRow0, 1)
		if renamed == raw {
			t.Fatal("mutation did not alter raw ci.yml")
		}
		if errs := checkHeaderPinsErrors(renamed, stripComments(renamed)); len(errs) == 0 {
			t.Fatal("expected checkHeaderPinsErrors to reject mislabelled action row")
		}
	})
}
