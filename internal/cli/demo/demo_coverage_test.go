// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-cli/internal/cli/firstrunbench"
)

func TestProbeIndexStatus_HTTPBranches(t *testing.T) {
	t.Parallel()

	t.Run("200 healthy", func(t *testing.T) {
		t.Parallel()
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"status":"healthy","repository_count":3,"queue":{"outstanding":0}}`))
		}))
		defer srv.Close()

		st, err := probeIndexStatus(context.Background(), srv.URL, "tok123")
		if err != nil {
			t.Fatalf("probeIndexStatus: %v", err)
		}
		if gotAuth != "Bearer tok123" {
			t.Fatalf("auth header = %q", gotAuth)
		}
		if !st.Complete() {
			t.Fatalf("expected Complete() == true, got %+v", st)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		if _, err := probeIndexStatus(context.Background(), srv.URL, ""); err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected 401 error, got %v", err)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{not-json`))
		}))
		defer srv.Close()

		if _, err := probeIndexStatus(context.Background(), srv.URL, ""); err == nil {
			t.Fatal("expected decode error")
		}
	})

	t.Run("invalid URL", func(t *testing.T) {
		t.Parallel()
		if _, err := probeIndexStatus(context.Background(), "http://[::1]:badport", ""); err == nil {
			t.Fatal("expected request error")
		}
	})
}

func TestPrintSuccessWriteJSONAndAskQuestion(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	res := Result{
		Project:     DefaultProject,
		Ready:       true,
		TotalMillis: 12000,
		FirstAnswer: Answer{
			Question: "Which workload?",
			Answer:   "workload:api-svc",
			Truth:    map[string]any{"level": "exact", "freshness": "fresh"},
		},
	}

	var human bytes.Buffer
	PrintSuccess(&human, res)
	out := human.String()
	for _, want := range []string{"eshu-demo", "First answer", "Truth: freshness=fresh level=exact", "Ask these next:", "eshu demo down --project eshu-demo"} {
		if !strings.Contains(out, want) {
			t.Errorf("PrintSuccess output missing %q:\n%s", want, out)
		}
	}

	var jsonBuf bytes.Buffer
	if err := WriteJSON(&jsonBuf, EnvelopeFor(res, nil)); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(jsonBuf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal WriteJSON output: %v", err)
	}
	if env.Data.Project != DefaultProject {
		t.Fatalf("env.Data.Project = %q", env.Data.Project)
	}

	// AskQuestion against embedded manifest's first question (MCP get_service_story).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{
			"answer_metadata":{"truth":{"level":"exact"}},
			"answer_packet":{"summary":"api-svc runs in prod"},
			"api_surface":{},
			"ci_cd_evidence":{},
			"code_to_runtime_trace":{},
			"deployment_evidence":{},
			"deployment_lanes":{},
			"deployment_overview":{},
			"service_identity":{},
			"service_name":"api-svc"
		}}}`))
	}))
	defer srv.Close()

	ans, err := AskQuestion(context.Background(), srv.URL, srv.URL, "k")
	if err != nil {
		t.Fatalf("AskQuestion: %v", err)
	}
	if ans.Answer != "api-svc runs in prod" {
		t.Fatalf("ans.Answer = %q", ans.Answer)
	}

	// NewRuntime wires ask closure cleanly.
	rt := NewRuntime(Options{Project: DefaultProject, ComposeFile: ComposeFileName, APIBase: srv.URL, MCPBase: srv.URL})
	gotAns, err := rt.ask(context.Background(), srv.URL, "k")
	if err != nil || gotAns.Answer != "api-svc runs in prod" {
		t.Fatalf("rt.ask = (%+v, %v)", gotAns, err)
	}
}

func TestParseImageStateFailureReasonsAndRunCommand(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		in      string
		want    ImageState
		wantErr bool
	}{
		{"", ImagesUnknown, false},
		{"present", ImagesPresent, false},
		{"absent", ImagesAbsent, false},
		{"maybe", ImagesUnknown, true},
	} {
		got, err := ParseImageState(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("ParseImageState(%q) = (%q, %v), want (%q, err=%v)", tc.in, got, err, tc.want, tc.wantErr)
		}
	}

	verdict := BenchmarkVerdict{
		Criteria: []firstrunbench.Criterion{
			{Name: firstrunbench.CriterionFirstAnswer, Status: firstrunbench.CriterionFail, Detail: "missing", Required: true},
			{Name: firstrunbench.CriterionTimeToAnswer, Status: firstrunbench.CriterionNotMeasured, Detail: "n/a", Required: false},
		},
	}
	reasons := verdict.FailureReasons()
	if len(reasons) != 1 || !strings.Contains(reasons[0], "missing") {
		t.Fatalf("FailureReasons = %v", reasons)
	}

	out, err := runCommand(context.Background(), []string{"ESHU_TEST_ENV=1"}, "/bin/sh", "-c", "printf ok")
	if err != nil || string(out) != "ok" {
		t.Fatalf("runCommand ok = (%q, %v)", string(out), err)
	}
	if _, err := runCommand(context.Background(), nil, "/bin/sh", "-c", "echo fail >&2; exit 2"); err == nil {
		t.Fatal("expected runCommand error on non-zero exit")
	}

	// RenderBenchmarkVerdict human output (passing + failing + empty mode + target).
	var benchBuf bytes.Buffer
	verdict.Mode = ""
	verdict.TTFAMillis = 45000
	verdict.TargetMillis = 60000
	verdict.PhaseMillis = map[string]int64{"preflight": 10, "build": 20, "up": 30, "ready": 40, "first_answer": 50}
	RenderBenchmarkVerdict(&benchBuf, verdict)
	if !strings.Contains(benchBuf.String(), "<unset>") || !strings.Contains(benchBuf.String(), "target:") {
		t.Fatalf("RenderBenchmarkVerdict output unexpected:\n%s", benchBuf.String())
	}
	verdict.Pass = true
	verdict.Mode = ModeWarm
	benchBuf.Reset()
	RenderBenchmarkVerdict(&benchBuf, verdict)
	if !strings.Contains(benchBuf.String(), "PASSED") {
		t.Fatalf("RenderBenchmarkVerdict PASSED missing:\n%s", benchBuf.String())
	}

	// callMCPTool error & JSON-in-text fallback branches.
	textSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"ok\":true,\"__truth\":{\"level\":\"exact\"}}"}]}}`))
	}))
	defer textSrv.Close()
	payload, err := callMCPTool(context.Background(), textSrv.URL, "k", Execute{Kind: executeMCP, Ref: "tool"})
	if err != nil || payload["ok"] != true {
		t.Fatalf("callMCPTool text JSON fallback = (%+v, %v)", payload, err)
	}

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"boom"}}`))
	}))
	defer errSrv.Close()
	if _, err := callMCPTool(context.Background(), errSrv.URL, "", Execute{Kind: executeMCP, Ref: "tool"}); err == nil {
		t.Fatal("expected JSON-RPC error")
	}

	httpErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer httpErrSrv.Close()
	if _, err := callMCPTool(context.Background(), httpErrSrv.URL, "", Execute{Kind: executeMCP, Ref: "tool"}); err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	if _, err := callHTTPRoute(context.Background(), httpErrSrv.URL, "k", Execute{Kind: executeHTTP, Ref: "GET /x"}); err == nil {
		t.Fatal("expected HTTP route 500 error")
	}
	if _, err := callHTTPRoute(context.Background(), httpErrSrv.URL, "", Execute{Kind: executeHTTP, Ref: "MALFORMED"}); err == nil {
		t.Fatal("expected malformed http ref error")
	}
	if got := (Question{Execute: Execute{Kind: executeHTTP, Ref: "GET /x"}}).RunnableForm(); !strings.Contains(got, "curl") {
		t.Fatalf("HTTP RunnableForm = %q", got)
	}
	if got := (Question{Execute: Execute{Kind: executeHTTP, Ref: "BAD"}}).RunnableForm(); got != "BAD" {
		t.Fatalf("bad HTTP RunnableForm = %q", got)
	}
	if got := (Question{Execute: Execute{Kind: "other"}}).RunnableForm(); got != "" {
		t.Fatalf("unknown RunnableForm = %q", got)
	}
	if got := (Question{Execute: Execute{Kind: executeMCP, Ref: "tool"}}).RunnableForm(); got != "eshu mcp call tool" {
		t.Fatalf("no-args MCP RunnableForm = %q", got)
	}
	if got := firstLine("line1\nline2"); got != "line1" {
		t.Fatalf("firstLine = %q", got)
	}
	if got := firstLine("single"); got != "single" {
		t.Fatalf("firstLine single = %q", got)
	}
	if got := (&Runtime{}).effectivePollInterval(); got != readyPollInterval {
		t.Fatalf("effectivePollInterval default = %v", got)
	}
	if c := evaluateTTFACriterion(Envelope{Data: Result{TotalMillis: 0}}, BenchmarkMeasurements{Mode: ModeWarm}); c.Status != firstrunbench.CriterionFail {
		t.Fatalf("zero TTFA should fail, got %+v", c)
	}
	if c := verdict.Criterion(firstrunbench.CriterionName("absent")); c.Status != "" {
		t.Fatalf("absent criterion should have empty status, got %+v", c)
	}
	if got := extractTruth(map[string]any{"truth": map[string]any{"level": "exact"}}); got["level"] != "exact" {
		t.Fatalf("extractTruth top-level truth = %+v", got)
	}
}
