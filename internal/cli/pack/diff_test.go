// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package pack

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/rulepack/evaluator"
)

const sampleFactsYAML = `- id: i-1
  kind: aws_ec2_instance
  scope_id: acct
  attributes:
    arn: "arn:i1"
    iam_instance_profile_arn: "arn:p1"
- id: p-1
  kind: aws_iam_instance_profile
  scope_id: acct
  attributes:
    arn: "arn:p1"
- id: tomb-1
  kind: aws_ec2_instance
  scope_id: acct
  tombstone: true
`

func TestDiffOfflineWithoutAndWithBaseline(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	candPath := writePackFile(t, dir, "cand.yaml", samplePackYAML)
	factsPath := writePackFile(t, dir, "facts.yaml", sampleFactsYAML)

	// Without baseline: all candidate intents/decisions are added.
	report, err := DiffOffline(OfflineDiffOptions{
		PackPath:  candPath,
		FactsPath: factsPath,
	})
	if err != nil {
		t.Fatalf("DiffOffline(no baseline) error = %v", err)
	}
	if report.Mode != "offline" || report.Facts != 2 || report.Baseline != nil {
		t.Fatalf("unexpected report header: %+v", report)
	}
	if report.Summary.AddedIntents != 2 || report.Summary.RemovedIntents != 0 || report.Summary.ChangedIntents != 0 || report.Summary.UnchangedIntents != 0 {
		t.Fatalf("unexpected intent summary: %+v", report.Summary)
	}
	if report.Summary.AddedDecisions != 1 {
		t.Fatalf("unexpected decision summary: %+v", report.Summary)
	}

	// Same pack as baseline (different version): semantic outputs unchanged!
	baseSameYAML := strings.Replace(samplePackYAML, "version: 1.0.0", "version: 0.9.0", 1)
	baseSamePath := writePackFile(t, dir, "base_same.yaml", baseSameYAML)
	unchangedReport, err := DiffOffline(OfflineDiffOptions{
		PackPath:     candPath,
		BaselinePath: baseSamePath,
		FactsPath:    factsPath,
	})
	if err != nil {
		t.Fatalf("DiffOffline(same baseline) error = %v", err)
	}
	if unchangedReport.Baseline == nil || unchangedReport.Summary.UnchangedIntents != 2 || unchangedReport.Summary.AddedIntents != 0 || unchangedReport.Summary.ChangedIntents != 0 {
		t.Fatalf("expected all intents unchanged, got %+v", unchangedReport.Summary)
	}

	// Modified candidate (different edge label + confidence): produces added, removed, and changed!
	candModifiedYAML := strings.Replace(samplePackYAML, "label: USES_PROFILE", "label: ATTACHED_PROFILE", 1)
	candModifiedYAML = strings.Replace(candModifiedYAML, "confidence: 0.95", "confidence: 0.92", 1)
	candModPath := writePackFile(t, dir, "cand_mod.yaml", candModifiedYAML)

	diffReport, err := DiffOffline(OfflineDiffOptions{
		PackPath:     candModPath,
		BaselinePath: candPath,
		FactsPath:    factsPath,
	})
	if err != nil {
		t.Fatalf("DiffOffline(modified) error = %v", err)
	}
	if diffReport.Summary.AddedIntents != 1 || diffReport.Summary.RemovedIntents != 1 || diffReport.Summary.ChangedDecisions != 1 {
		t.Fatalf("unexpected modified diff summary: %+v", diffReport.Summary)
	}

	// Modified property on same edge key produces ChangedIntent.
	candPropYAML := strings.Replace(samplePackYAML, "source_fact: {ref: left.id}", "source_fact: {ref: right.id}", 1)
	candPropPath := writePackFile(t, dir, "cand_prop.yaml", candPropYAML)
	propReport, err := DiffOffline(OfflineDiffOptions{
		PackPath:     candPropPath,
		BaselinePath: candPath,
		FactsPath:    factsPath,
	})
	if err != nil {
		t.Fatalf("DiffOffline(prop changed) error = %v", err)
	}
	if propReport.Summary.ChangedIntents != 1 {
		t.Fatalf("expected 1 changed intent, got %+v", propReport.Summary)
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderDiff(&textBuf, false, diffReport); err != nil {
		t.Fatal(err)
	}
	text := textBuf.String()
	if !strings.Contains(text, "+ intent ") || !strings.Contains(text, "- intent ") || !strings.Contains(text, "Baseline:") {
		t.Fatalf("diff text = %q", text)
	}
	var propText bytes.Buffer
	if err := RenderDiff(&propText, false, propReport); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(propText.String(), "~ intent ") {
		t.Fatalf("prop diff text = %q", propText.String())
	}
	if err := RenderDiff(&jsonBuf, true, diffReport); err != nil {
		t.Fatal(err)
	}
	var decoded DiffReport
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Summary != diffReport.Summary {
		t.Fatalf("decoded JSON summary = %+v, want %+v", decoded.Summary, diffReport.Summary)
	}
}

func TestDiffOfflineAdmissionDecisionStateFlip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	basePath := writePackFile(t, dir, "base.yaml", samplePackYAML)
	candYAML := strings.Replace(samplePackYAML, "min_confidence: 0.9", "min_confidence: 0.99", 1)
	candPath := writePackFile(t, dir, "cand.yaml", candYAML)
	factsPath := writePackFile(t, dir, "facts.yaml", sampleFactsYAML)

	report, err := DiffOffline(OfflineDiffOptions{
		PackPath:     candPath,
		BaselinePath: basePath,
		FactsPath:    factsPath,
	})
	if err != nil {
		t.Fatalf("DiffOffline(state flip) error = %v", err)
	}
	if report.Summary.ChangedDecisions != 1 || report.Summary.AddedDecisions != 0 || report.Summary.RemovedDecisions != 0 {
		t.Fatalf("unexpected decision summary: %+v", report.Summary)
	}
	if report.Summary.ChangedIntents != 1 || report.Summary.AddedIntents != 0 || report.Summary.RemovedIntents != 1 {
		t.Fatalf("unexpected intent summary (flipped admission_decision must be changed, not added+removed): %+v", report.Summary)
	}
	if len(report.Intents.Changed) != 1 || report.Intents.Changed[0].Before.Kind != string(evaluator.IntentAdmissionDecision) {
		t.Fatalf("changed intents = %+v", report.Intents.Changed)
	}
	if report.Intents.Changed[0].Before.State != "admitted" || report.Intents.Changed[0].After.State != "rejected" {
		t.Fatalf("changed decision intent states = %q -> %q", report.Intents.Changed[0].Before.State, report.Intents.Changed[0].After.State)
	}
	if len(report.Intents.Removed) != 1 || report.Intents.Removed[0].Kind != string(evaluator.IntentEdge) {
		t.Fatalf("removed intents = %+v, want only retracted edge intent", report.Intents.Removed)
	}
}

func TestLoadFactsFileFormatsAndErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	jsonArray := writePackFile(t, dir, "arr.json", `[{"id":"i-1","kind":"aws_ec2_instance","scope_id":"acct"}]`)
	facts, err := LoadFactsFile(jsonArray)
	if err != nil || len(facts) != 1 {
		t.Fatalf("json array facts = (%v, %v)", facts, err)
	}

	jsonObj := writePackFile(t, dir, "obj.json", `{"facts":[{"id":"i-1","kind":"aws_ec2_instance","scope_id":"acct"}]}`)
	facts, err = LoadFactsFile(jsonObj)
	if err != nil || len(facts) != 1 {
		t.Fatalf("json object facts = (%v, %v)", facts, err)
	}

	yamlObj := writePackFile(t, dir, "obj.yaml", "facts:\n  - id: i-1\n    kind: aws_ec2_instance\n    scope_id: acct\n")
	facts, err = LoadFactsFile(yamlObj)
	if err != nil || len(facts) != 1 {
		t.Fatalf("yaml object facts = (%v, %v)", facts, err)
	}

	emptyPath := writePackFile(t, dir, "empty.yaml", "   \n")
	if _, err := LoadFactsFile(emptyPath); err == nil {
		t.Fatal("expected error for empty facts file")
	}
	badJSON := writePackFile(t, dir, "bad.json", `[{"unknown_field":1}]`)
	if _, err := LoadFactsFile(badJSON); err == nil {
		t.Fatal("expected error for unknown JSON field")
	}
	if _, err := LoadFactsFile(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("expected error for missing facts file")
	}
}

type fakeStatusErr struct {
	code int
	msg  string
}

func (e fakeStatusErr) Error() string       { return e.msg }
func (e fakeStatusErr) HTTPStatusCode() int { return e.code }

type stubDiffPoster struct {
	gotPath string
	gotReq  RemoteDiffRequest
	resp    map[string]any
	err     error
}

func (s *stubDiffPoster) PostEnvelope(path string, body, result any) error {
	s.gotPath = path
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &s.gotReq); err != nil {
		return err
	}
	if s.err != nil {
		return s.err
	}
	if s.resp != nil && result != nil {
		respRaw, err := json.Marshal(s.resp)
		if err != nil {
			return err
		}
		return json.Unmarshal(respRaw, result)
	}
	return nil
}

func TestDiffRemoteSuccessAndErrorClassification(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	candPath := writePackFile(t, dir, "cand.yaml", samplePackYAML)
	basePath := writePackFile(t, dir, "base.yaml", strings.Replace(samplePackYAML, "version: 1.0.0", "version: 0.9.0", 1))

	poster := &stubDiffPoster{
		resp: map[string]any{
			"data":  map[string]any{"added_edges": 3},
			"error": nil,
		},
	}
	res, err := DiffRemote(poster, RemoteDiffOptions{PackPath: candPath, BaselinePath: basePath})
	if err != nil {
		t.Fatalf("DiffRemote() error = %v", err)
	}
	if poster.gotPath != "/api/v0/rule-packs/diff" {
		t.Fatalf("path = %q", poster.gotPath)
	}
	if poster.gotReq.PackName != "ec2_uses_profile" || !strings.HasPrefix(poster.gotReq.PackDigest, "sha256:") || poster.gotReq.BaselineYAML == "" {
		t.Fatalf("unexpected request payload: %+v", poster.gotReq)
	}
	if res.Mode != "remote" || res.PackName != "ec2_uses_profile" {
		t.Fatalf("unexpected remote result: %+v", res)
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderRemoteDiff(&textBuf, false, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textBuf.String(), "Remote pack diff: pack=ec2_uses_profile") {
		t.Fatalf("text = %q", textBuf.String())
	}
	if err := RenderRemoteDiff(&jsonBuf, true, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jsonBuf.String(), `"added_edges": 3`) {
		t.Fatalf("json = %q", jsonBuf.String())
	}

	cases := []struct {
		name    string
		err     error
		resp    map[string]any
		wantSub string
	}{
		{"404", fakeStatusErr{code: http.StatusNotFound, msg: "not found"}, nil, "HTTP 404"},
		{"501", fakeStatusErr{code: http.StatusNotImplemented, msg: "not implemented"}, nil, "HTTP 501"},
		{"401", fakeStatusErr{code: http.StatusUnauthorized, msg: "unauthorized"}, nil, "authentication failed"},
		{"500", fakeStatusErr{code: http.StatusInternalServerError, msg: "boom"}, nil, "HTTP 500"},
		{"transport", errors.New("dial refused"), nil, "dial refused"},
		{"envelope error", nil, map[string]any{"error": map[string]any{"code": "invalid_pack", "message": "bad rule"}}, "invalid_pack"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &stubDiffPoster{err: tc.err, resp: tc.resp}
			_, err := DiffRemote(p, RemoteDiffOptions{PackPath: candPath})
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("DiffRemote(%s) err = %v, want substring %q", tc.name, err, tc.wantSub)
			}
		})
	}

	if _, err := DiffRemote(nil, RemoteDiffOptions{PackPath: candPath}); err == nil {
		t.Fatal("expected error for nil poster")
	}
	badPack := writePackFile(t, dir, "bad.yaml", "api_version: bad\n")
	if _, err := DiffRemote(poster, RemoteDiffOptions{PackPath: badPack}); err == nil {
		t.Fatal("expected error for invalid candidate pack")
	}
	if _, err := DiffRemote(poster, RemoteDiffOptions{PackPath: candPath, BaselinePath: badPack}); err == nil {
		t.Fatal("expected error for invalid baseline pack")
	}

	// Cover additional envelope error variants.
	for _, resp := range []map[string]any{
		{"error": "string-err"},
		{"error": map[string]any{"message": "msg-only"}},
		{"error": map[string]any{"code": "code_only"}},
		{"error": map[string]any{}},
	} {
		if err := extractEnvelopeError(resp); err == nil {
			t.Fatalf("expected error for %+v", resp)
		}
	}
}

func TestDiffHelpersCompositeKeysAndErrors(t *testing.T) {
	t.Parallel()

	in := evaluator.Intent{
		Kind:           evaluator.IntentEdge,
		Label:          "OWNS",
		FromKeys:       map[string]string{"repo": "a", "path": "b"},
		ToKeys:         map[string]string{"team": "sec"},
		ListProperties: map[string][]string{"tags": {"x", "y"}},
	}
	entry := toIntentEntry(in)
	if !strings.Contains(entry.Key, "from_keys=path=b,repo=a") || !strings.Contains(entry.Key, "to_keys=team=sec") {
		t.Fatalf("composite intent key = %q", entry.Key)
	}
	if len(entry.ListProperties["tags"]) != 2 {
		t.Fatalf("ListProperties not cloned: %+v", entry.ListProperties)
	}

	admitIn := evaluator.Intent{
		Kind:       evaluator.IntentAdmissionDecision,
		DecisionID: "dec-1",
	}
	if k := intentKey(admitIn); !strings.Contains(k, "decision=dec-1") {
		t.Fatalf("admission decision key = %q", k)
	}

	// Removed decision coverage.
	decDiff, unchanged, err := diffDecisions(
		[]evaluator.Decision{{ID: "d-old", Rule: "r1", State: "admitted"}},
		nil,
	)
	if err != nil {
		t.Fatalf("diffDecisions(removed) error = %v", err)
	}
	if unchanged != 0 || len(decDiff.Removed) != 1 || decDiff.Removed[0].ID != "d-old" {
		t.Fatalf("decDiff = %+v unchanged=%d", decDiff, unchanged)
	}

	// DiffOffline error branches.
	dir := t.TempDir()
	candPath := writePackFile(t, dir, "cand.yaml", samplePackYAML)
	badPack := writePackFile(t, dir, "bad.yaml", "api_version: bad\n")
	factsPath := writePackFile(t, dir, "facts.yaml", sampleFactsYAML)
	if _, err := DiffOffline(OfflineDiffOptions{PackPath: candPath, FactsPath: filepath.Join(dir, "missing.yaml")}); err == nil {
		t.Fatal("expected missing facts error")
	}
	if _, err := DiffOffline(OfflineDiffOptions{PackPath: badPack, FactsPath: factsPath}); err == nil {
		t.Fatal("expected bad candidate pack error")
	}
	if _, err := DiffOffline(OfflineDiffOptions{PackPath: candPath, BaselinePath: badPack, FactsPath: factsPath}); err == nil {
		t.Fatal("expected bad baseline pack error")
	}
}

func TestDiffIntentsKeyEscapingAndDuplicateDetection(t *testing.T) {
	t.Parallel()

	// Values containing raw delimiters ('|', '=', ',') must produce distinct
	// keys rather than colliding and silently overwriting earlier intents.
	a := evaluator.Intent{
		Kind:  evaluator.IntentEdge,
		Label: "A|from=B",
		To:    "C",
	}
	b := evaluator.Intent{
		Kind:  evaluator.IntentEdge,
		Label: "A",
		From:  "B",
		To:    "C",
	}
	if intentKey(a) == intentKey(b) {
		t.Fatalf("delimiter collision between distinct intents: %q == %q", intentKey(a), intentKey(b))
	}
	diff, unchanged, err := diffIntents(nil, []evaluator.Intent{a, b})
	if err != nil {
		t.Fatalf("diffIntents(distinct delimiter intents) error = %v", err)
	}
	if len(diff.Added) != 2 || unchanged != 0 {
		t.Fatalf("got added=%d unchanged=%d, want 2/0", len(diff.Added), unchanged)
	}

	// Map keys/values containing ',' or '=' must not collide in formatKV.
	kvA := evaluator.Intent{
		Kind:     evaluator.IntentEdge,
		FromKeys: map[string]string{"a": "1,b=2"},
	}
	kvB := evaluator.Intent{
		Kind:     evaluator.IntentEdge,
		FromKeys: map[string]string{"a": "1", "b": "2"},
	}
	if intentKey(kvA) == intentKey(kvB) {
		t.Fatalf("formatKV delimiter collision: %q == %q", intentKey(kvA), intentKey(kvB))
	}

	// Literal backslashes must be escaped so a trailing '\' before a delimiter
	// cannot collide with an escaped delimiter.
	bsA := evaluator.Intent{
		Kind:  evaluator.IntentEdge,
		Label: `A\|from\=B`,
	}
	bsB := evaluator.Intent{
		Kind:  evaluator.IntentEdge,
		Label: `A|from=B`,
	}
	if intentKey(bsA) == intentKey(bsB) {
		t.Fatalf("backslash escaping collision: %q == %q", intentKey(bsA), intentKey(bsB))
	}
	if got := encodeKeyPart(`a\b|c=d,e`); got != `a\\b\|c\=d\,e` {
		t.Fatalf("encodeKeyPart(a\\b|c=d,e) = %q, want a\\\\b\\|c\\=d\\,e", got)
	}

	// Genuine duplicate intent keys on either side must fail closed instead of
	// silently overwriting.
	if _, _, err := diffIntents(nil, []evaluator.Intent{a, a}); err == nil || !strings.Contains(err.Error(), "duplicate candidate intent key") {
		t.Fatalf("diffIntents(duplicate candidate) err = %v, want duplicate candidate intent key", err)
	}
	if _, _, err := diffIntents([]evaluator.Intent{a, a}, nil); err == nil || !strings.Contains(err.Error(), "duplicate baseline intent key") {
		t.Fatalf("diffIntents(duplicate baseline) err = %v, want duplicate baseline intent key", err)
	}
}

func TestDiffDecisionsRejectsDuplicateIDs(t *testing.T) {
	t.Parallel()

	d := evaluator.Decision{ID: "dec-1", Rule: "r1", State: "admitted"}
	if _, _, err := diffDecisions(nil, []evaluator.Decision{d, d}); err == nil || !strings.Contains(err.Error(), "duplicate candidate decision ID") {
		t.Fatalf("diffDecisions(duplicate candidate) err = %v, want duplicate candidate decision ID", err)
	}
	if _, _, err := diffDecisions([]evaluator.Decision{d, d}, nil); err == nil || !strings.Contains(err.Error(), "duplicate baseline decision ID") {
		t.Fatalf("diffDecisions(duplicate baseline) err = %v, want duplicate baseline decision ID", err)
	}
}
