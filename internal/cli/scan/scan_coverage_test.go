// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package scan

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type stubCoverageClient struct {
	payloads map[string]string
	err      error
}

func (f stubCoverageClient) Get(path string, result any) error {
	if f.err != nil {
		return f.err
	}
	raw, ok := f.payloads[path]
	if !ok {
		return errors.New("not found")
	}
	return json.Unmarshal([]byte(raw), result)
}

func TestFetchHelpersAndWaitInterval(t *testing.T) {
	t.Parallel()

	client := stubCoverageClient{payloads: map[string]string{
		statusEndpoint:     `{"health":{"state":"healthy"},"queue":{"outstanding":0}}`,
		queryProbeEndpoint: `{"count":1}`,
	}}
	st, err := FetchPipelineStatus(client)
	if err != nil || st.Health.State != "healthy" {
		t.Fatalf("FetchPipelineStatus = (%+v, %v)", st, err)
	}
	probe, err := FetchQueryProbe(client)
	if err != nil || probe["count"].(float64) != 1 {
		t.Fatalf("FetchQueryProbe = (%+v, %v)", probe, err)
	}

	errClient := stubCoverageClient{err: errors.New("boom")}
	if _, err := FetchPipelineStatus(errClient); err == nil {
		t.Fatal("expected status error")
	}
	if _, err := FetchQueryProbe(errClient); err == nil {
		t.Fatal("expected probe error")
	}

	if err := waitInterval(context.Background(), 0); err != nil {
		t.Fatalf("waitInterval(0) = %v", err)
	}
	if err := waitInterval(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("waitInterval(1ms) = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(waitInterval(ctx, time.Second), context.Canceled) {
		t.Fatal("expected context.Canceled")
	}
}
