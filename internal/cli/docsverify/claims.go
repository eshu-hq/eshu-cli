// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"regexp"
	"sort"
	"strings"
)

var (
	backtickPattern         = regexp.MustCompile("`([^`]+)`")
	httpEndpointPattern     = regexp.MustCompile(`\b(GET|POST|PUT|PATCH|DELETE)\s+(/[A-Za-z0-9{}_.:/?=&%-]+)`)
	envVarPattern           = regexp.MustCompile(`\bESHU_[A-Z0-9_]*[A-Z0-9]\b`)
	endpointPlaceholderExpr = regexp.MustCompile(`\{[^}/]+\}`)
	escapedPlaceholderExpr  = regexp.MustCompile(`\\\{[^}]+\\\}`)
)

type extractedClaim struct {
	claimType  string
	text       string
	normalized string
	line       int
	byteOffset int
	byteLength int
}

func extractClaims(content string) []extractedClaim {
	claims := []extractedClaim{}
	lineByteOffset := 0
	for lineNumber, line := range strings.Split(content, "\n") {
		lineClaims := map[string]extractedClaim{}
		for _, match := range backtickPattern.FindAllStringSubmatchIndex(line, -1) {
			inner := line[match[2]:match[3]]
			claim := classifyClaim(inner, lineNumber+1)
			if claim.claimType != "" {
				claimStart := strings.Index(line[match[0]:], claim.text)
				if claimStart >= 0 {
					claim.byteOffset = lineByteOffset + match[0] + claimStart
					claim.byteLength = len(claim.text)
				}
			}
			addExtractedClaim(lineClaims, claim)
		}
		for _, claim := range localPathClaimsFromMarkdownLinks(line, lineNumber+1) {
			stampByteWindow(line, lineByteOffset, &claim)
			addExtractedClaim(lineClaims, claim)
		}
		for _, claim := range containerImageClaimsFromLine(line, lineNumber+1) {
			stampByteWindow(line, lineByteOffset, &claim)
			addExtractedClaim(lineClaims, claim)
		}
		for _, match := range httpEndpointPattern.FindAllStringSubmatchIndex(line, -1) {
			text := line[match[0]:match[1]]
			claim := extractedClaim{
				claimType:  ClaimTypeHTTPEndpoint,
				text:       text,
				normalized: endpointKey(line[match[2]:match[3]], line[match[4]:match[5]]),
				line:       lineNumber + 1,
				byteOffset: lineByteOffset + match[0],
				byteLength: len(text),
			}
			addExtractedClaim(lineClaims, claim)
		}
		for _, loc := range envVarPattern.FindAllStringIndex(line, -1) {
			text := line[loc[0]:loc[1]]
			claim := extractedClaim{
				claimType:  ClaimTypeEnvironmentVariable,
				text:       text,
				normalized: text,
				line:       lineNumber + 1,
				byteOffset: lineByteOffset + loc[0],
				byteLength: len(text),
			}
			addExtractedClaim(lineClaims, claim)
		}
		keys := make([]string, 0, len(lineClaims))
		for key := range lineClaims {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			claims = append(claims, lineClaims[key])
		}
		lineByteOffset += len(line) + 1
	}
	return claims
}

func stampByteWindow(line string, lineByteOffset int, claim *extractedClaim) {
	if claim.text == "" {
		return
	}
	idx := strings.Index(line, claim.text)
	if idx < 0 {
		return
	}
	claim.byteOffset = lineByteOffset + idx
	claim.byteLength = len(claim.text)
}

func classifyClaim(raw string, line int) extractedClaim {
	text := normalizeSnippet(raw)
	if command := normalizeEshuCommand(text); command != "" {
		return extractedClaim{claimType: ClaimTypeCLICommand, text: text, normalized: command, line: line}
	}
	if endpoint := httpEndpointPattern.FindStringSubmatch(text); len(endpoint) == 3 {
		return extractedClaim{
			claimType:  ClaimTypeHTTPEndpoint,
			text:       text,
			normalized: endpointKey(endpoint[1], endpoint[2]),
			line:       line,
		}
	}
	if envVar := envVarPattern.FindString(text); envVar != "" && envVar == text {
		return extractedClaim{claimType: ClaimTypeEnvironmentVariable, text: text, normalized: envVar, line: line}
	}
	if localPath := normalizeLocalPathClaim(text); localPath != "" {
		return extractedClaim{claimType: ClaimTypeLocalPath, text: text, normalized: localPath, line: line}
	}
	if imageRef := normalizeInlineContainerImageRefClaim(text); imageRef != "" {
		return extractedClaim{claimType: ClaimTypeContainerImageRef, text: text, normalized: imageRef, line: line}
	}
	if strings.HasPrefix(text, "terraform/") {
		terraformAddress := NormalizeTerraformAddressClaim(text)
		return extractedClaim{claimType: ClaimTypeTerraformAddress, text: text, normalized: terraformAddress, line: line}
	}
	lower := strings.ToLower(text)
	for _, prefix := range []string{"terraform ", "kubectl ", "helm ", "aws "} {
		if strings.HasPrefix(lower, prefix) {
			return extractedClaim{claimType: ClaimTypeShellCommand, text: text, normalized: strings.Fields(text)[0], line: line}
		}
	}
	return extractedClaim{}
}

func addExtractedClaim(claims map[string]extractedClaim, claim extractedClaim) {
	if claim.claimType == "" || claim.normalized == "" {
		return
	}
	claims[claim.claimType+"\x00"+claim.normalized] = claim
}

func commandKey(path []string) string {
	parts := make([]string, 0, len(path))
	for _, part := range path {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " ")
}

func endpointKey(method, path string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimRight(strings.TrimSpace(path), ".,);")
	if method == "" || path == "" {
		return ""
	}
	if idx := strings.Index(path, "?"); idx >= 0 {
		path = path[:idx]
	}
	path = canonicalEndpointTemplate(path)
	return method + " " + path
}

func normalizeEshuCommand(text string) string {
	text = strings.TrimPrefix(strings.TrimSpace(text), "$ ")
	fields := strings.Fields(text)
	if len(fields) == 0 || fields[0] != "eshu" {
		return ""
	}
	parts := []string{}
	for _, field := range fields[1:] {
		if strings.HasPrefix(field, "-") || field == "." || strings.HasPrefix(field, "/") {
			break
		}
		if isDocumentedArgument(field) {
			break
		}
		parts = append(parts, strings.ToLower(strings.Trim(field, ".,);")))
	}
	return commandKey(parts)
}

func isDocumentedArgument(field string) bool {
	field = strings.TrimSpace(strings.Trim(field, ".,);"))
	return (strings.HasPrefix(field, "<") && strings.HasSuffix(field, ">")) ||
		(strings.HasPrefix(field, "[") && strings.HasSuffix(field, "]"))
}

func canonicalEndpointTemplate(path string) string {
	return endpointPlaceholderExpr.ReplaceAllString(path, "{}")
}

func newEndpointTemplate(method, path string) endpointTemplate {
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimRight(strings.TrimSpace(path), ".,);")
	if method == "" || !strings.Contains(path, "{") {
		return endpointTemplate{}
	}
	if idx := strings.Index(path, "?"); idx >= 0 {
		path = path[:idx]
	}
	pattern := regexp.QuoteMeta(path)
	pattern = escapedPlaceholderExpr.ReplaceAllString(pattern, `[^/]+`)
	return endpointTemplate{method: method, regex: regexp.MustCompile("^" + pattern + "$")}
}

func (v *Verifier) endpointTemplateMatches(normalized string) bool {
	method, path, ok := strings.Cut(normalized, " ")
	if !ok {
		return false
	}
	for _, template := range v.endpointTemplates {
		if template.method == method && template.regex.MatchString(path) {
			return true
		}
	}
	return false
}

func normalizeSnippet(raw string) string {
	return strings.TrimSpace(strings.Trim(raw, "`"))
}
