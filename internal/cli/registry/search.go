// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/eshu-hq/eshu-cli/internal/cli/evidredact"
	"github.com/eshu-hq/eshu-cli/internal/cli/jsonwrite"
	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
	sdkregistry "github.com/eshu-hq/eshu-sdk/registry"
)

// IndexEnvVar is the fallback environment variable naming the index file or
// HTTP(S) URL used when `--index` is omitted on `eshu registry search`.
const IndexEnvVar = "ESHU_REGISTRY_INDEX"

const defaultHTTPTimeout = 15 * time.Second

// SearchOptions configures `eshu registry search`.
type SearchOptions struct {
	IndexSource string
	Query       string
	Type        string
	Channel     string
	Publisher   string
	HTTPClient  *http.Client
}

// SearchResult is the deterministic output of `eshu registry search`.
type SearchResult struct {
	Source  string              `json:"source"`
	Query   string              `json:"query,omitempty"`
	Total   int                 `json:"total"`
	Matched int                 `json:"matched"`
	Entries []sdkregistry.Entry `json:"entries"`
}

// Search loads a CommunityExtensionIndex from a local file or HTTP(S) URL,
// filters entries by query, component type, lifecycle channel, and publisher,
// and returns them sorted deterministically by componentId.
func Search(ctx context.Context, opts SearchOptions) (SearchResult, error) {
	source := strings.TrimSpace(opts.IndexSource)
	if source == "" {
		source = strings.TrimSpace(os.Getenv(IndexEnvVar))
	}
	if source == "" {
		return SearchResult{}, fmt.Errorf("registry index source is required: pass --index <file-or-url> or set %s", IndexEnvVar)
	}

	wantType, err := normalizeComponentType(opts.Type)
	if err != nil {
		return SearchResult{}, err
	}

	raw, safeSource, err := loadIndexBytes(ctx, source, opts.HTTPClient)
	if err != nil {
		return SearchResult{}, err
	}
	index, err := sdkregistry.DecodeIndex(raw)
	if err != nil {
		return SearchResult{}, fmt.Errorf("decode registry index %s: %w", safeSource, err)
	}

	query := strings.TrimSpace(opts.Query)
	wantChannel := strings.ToLower(strings.TrimSpace(opts.Channel))
	wantPublisher := strings.ToLower(strings.TrimSpace(opts.Publisher))

	matched := make([]sdkregistry.Entry, 0, len(index.Entries))
	for _, entry := range index.Entries {
		if wantType != "" && normalizeEntryType(entry.ComponentType) != wantType {
			continue
		}
		if wantChannel != "" && strings.ToLower(strings.TrimSpace(entry.LifecycleChannel)) != wantChannel {
			continue
		}
		if wantPublisher != "" && strings.ToLower(strings.TrimSpace(entry.Publisher)) != wantPublisher {
			continue
		}
		if query != "" && !entryMatchesQuery(entry, query) {
			continue
		}
		matched = append(matched, entry)
	}

	slices.SortFunc(matched, func(a, b sdkregistry.Entry) int {
		return cmp.Or(
			cmp.Compare(a.ComponentID, b.ComponentID),
			cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.Publisher, b.Publisher),
		)
	})

	return SearchResult{
		Source:  safeSource,
		Query:   query,
		Total:   len(index.Entries),
		Matched: len(matched),
		Entries: matched,
	}, nil
}

func normalizeComponentType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "":
		return "", nil
	case sdkregistry.ComponentTypeCollector:
		return sdkregistry.ComponentTypeCollector, nil
	case "rule_pack", sdkregistry.ComponentTypeRulePack:
		return sdkregistry.ComponentTypeRulePack, nil
	case sdkregistry.ComponentTypeReducer:
		return sdkregistry.ComponentTypeReducer, nil
	default:
		return "", fmt.Errorf("unsupported component type %q (want collector, rule_pack, or reducer)", raw)
	}
}

func normalizeEntryType(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "rule_pack" {
		return sdkregistry.ComponentTypeRulePack
	}
	return v
}

func loadIndexBytes(ctx context.Context, source string, client *http.Client) ([]byte, string, error) {
	lower := strings.ToLower(source)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		safeURL := evidredact.Endpoint(source)
		raw, err := fetchIndexURL(ctx, source, safeURL, client)
		return raw, safeURL, err
	}
	raw, err := readBoundedFile(source, sdkregistry.MaxIndexBytes)
	return raw, source, err
}

func fetchIndexURL(ctx context.Context, rawURL, safeURL string, client *http.Client) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout:   defaultHTTPTimeout,
			Transport: traceprop.NewTransport(nil),
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for registry index %s: %w", safeURL, sanitizeURLError(err, rawURL, safeURL))
	}
	traceprop.InjectRequest(req)

	resp, err := httpClient.Do(req) // #nosec G107 -- operator-supplied registry index URL with bounded timeout and size cap
	if err != nil {
		return nil, fmt.Errorf("fetch registry index %s: %w", safeURL, sanitizeURLError(err, rawURL, safeURL))
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch registry index %s: HTTP %d", safeURL, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, sdkregistry.MaxIndexBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read registry index %s: %w", safeURL, sanitizeURLError(err, rawURL, safeURL))
	}
	if int64(len(raw)) > sdkregistry.MaxIndexBytes {
		return nil, fmt.Errorf("registry index %s exceeds maximum size of %d bytes", safeURL, sdkregistry.MaxIndexBytes)
	}
	return raw, nil
}

type redactedError struct {
	msg   string
	cause error
}

func (e redactedError) Error() string { return e.msg }
func (e redactedError) Unwrap() error { return e.cause }

func sanitizeURLError(err error, rawURL, safeURL string) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		redactedURL := evidredact.Endpoint(ue.URL)
		if redactedURL == "" {
			redactedURL = safeURL
		}
		return &url.Error{
			Op:  ue.Op,
			URL: redactedURL,
			Err: sanitizeURLError(ue.Err, rawURL, safeURL),
		}
	}
	msg := err.Error()
	if rawURL != "" && strings.Contains(msg, rawURL) {
		msg = strings.ReplaceAll(msg, rawURL, safeURL)
	}
	cleaned := evidredact.Text(msg, nil)
	if cleaned != err.Error() {
		return redactedError{msg: cleaned, cause: err}
	}
	return err
}

func entryMatchesQuery(entry sdkregistry.Entry, query string) bool {
	needle := strings.ToLower(query)
	haystacks := []string{
		entry.ComponentID,
		entry.Publisher,
		entry.Version,
		entry.LifecycleChannel,
		entry.ComponentType,
		entry.CompatibleCore,
		entry.Source.Repository,
		entry.Telemetry.MetricsPrefix,
		entry.Publication.Status,
	}
	haystacks = append(haystacks, entry.CollectorKinds...)
	haystacks = append(haystacks, entry.EmittedGraph.Nodes...)
	haystacks = append(haystacks, entry.EmittedGraph.Edges...)
	haystacks = append(haystacks, entry.EmittedGraph.Findings...)
	for _, f := range entry.EmittedFacts {
		haystacks = append(haystacks, f.Kind)
	}
	for _, f := range entry.ConsumedFacts {
		haystacks = append(haystacks, f.Kind)
	}
	for _, h := range haystacks {
		if strings.Contains(strings.ToLower(h), needle) {
			return true
		}
	}
	return false
}

// RenderSearch writes a SearchResult as JSON or a deterministic text table.
func RenderSearch(w io.Writer, jsonOutput bool, result SearchResult) error {
	if jsonOutput {
		return jsonwrite.Write(w, result)
	}
	if len(result.Entries) == 0 {
		_, err := fmt.Fprintln(w, "No matching registry entries found.")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "COMPONENT_ID\tTYPE\tVERSION\tCHANNEL\tPUBLISHER\tINSTALLABLE"); err != nil {
		return err
	}
	for _, entry := range result.Entries {
		if _, err := fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\t%s\t%t\n",
			entry.ComponentID,
			entry.ComponentType,
			entry.Version,
			entry.LifecycleChannel,
			entry.Publisher,
			entry.Installable,
		); err != nil {
			return err
		}
	}
	return tw.Flush()
}
