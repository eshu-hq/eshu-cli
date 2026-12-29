// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eshu-hq/eshu-cli/internal/cli/traceprop"
)

const (
	// DefaultMaxAPIResponseBytes caps how many bytes APIContainerImageResolver
	// reads from a single supply-chain API response (4 MiB).
	DefaultMaxAPIResponseBytes int64 = 4 << 20

	eshuEnvelopeMIMEType = "application/eshu.envelope+json"
	defaultAPITimeout    = 30 * time.Second
)

// APIImageClientConfig configures HTTP lookups for APIContainerImageResolver.
type APIImageClientConfig struct {
	BaseURL          string
	APIKey           string
	HTTPClient       *http.Client
	MaxResponseBytes int64
}

type containerImageIdentityPage struct {
	Identities []struct {
		IdentityID string `json:"identity_id"`
		ImageRef   string `json:"image_ref"`
		Outcome    string `json:"outcome"`
	} `json:"identities"`
}

type containerImageIdentityEnvelope struct {
	Data  containerImageIdentityPage `json:"data"`
	Error *EnvelopeError             `json:"error"`
}

// APIContainerImageResolver builds the resolver that checks documented
// container image references against the Eshu supply-chain API with bounded
// HTTP response reads (io.LimitReader) and clean body draining.
//
// Transport errors, HTTP >=400 responses, oversized payloads, malformed JSON,
// and error envelopes all yield an unsupported resolution (missing_evidence)
// rather than a false contradiction.
func APIContainerImageResolver(cfg APIImageClientConfig) ContainerImageResolver {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultAPITimeout, Transport: traceprop.NewTransport(nil)}
	}
	maxBytes := cfg.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxAPIResponseBytes
	}
	cache := map[string]ContainerImageResolution{}
	return func(_ DocumentInput, imageRef string) ContainerImageResolution {
		normalized := NormalizeContainerImageRefClaim(imageRef)
		if normalized == "" || baseURL == "" {
			return ContainerImageResolution{}
		}
		if cached, ok := cache[normalized]; ok {
			return cached
		}
		res := fetchContainerImageIdentity(httpClient, baseURL, cfg.APIKey, maxBytes, normalized)
		cache[normalized] = res
		return res
	}
}

func fetchContainerImageIdentity(
	client *http.Client,
	baseURL string,
	apiKey string,
	maxBytes int64,
	normalized string,
) ContainerImageResolution {
	query := url.Values{}
	query.Set("image_ref", normalized)
	query.Set("limit", "1")
	endpoint := baseURL + "/api/v0/supply-chain/container-images/identities?" + query.Encode()

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return ContainerImageResolution{}
	}
	req.Header.Set("Accept", eshuEnvelopeMIMEType)
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	traceprop.InjectRequest(req)
	resp, err := client.Do(req) // #nosec G704 -- operator-configured Eshu API endpoint
	if err != nil {
		return ContainerImageResolution{}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || int64(len(body)) > maxBytes {
		return ContainerImageResolution{}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return ContainerImageResolution{}
	}
	var envelope containerImageIdentityEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Error != nil {
		return ContainerImageResolution{}
	}
	return ContainerImageResolution{
		Supported: true,
		Exists:    len(envelope.Data.Identities) > 0,
	}
}
