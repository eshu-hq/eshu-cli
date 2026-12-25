// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	markdownLinkPattern            = regexp.MustCompile(`\[[^\]]+\]\(([^)\s]+)\)`)
	containerImageDirectivePattern = regexp.MustCompile(`(?i)\bimage:\s*["']?([^"'\s#]+)["']?`)
	containerImageFromPattern      = regexp.MustCompile(`(?i)^\s*FROM\s+([^"'\s#]+)`)
	containerImageTokenPattern     = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._:-]*(?:/[A-Za-z0-9][A-Za-z0-9._-]*)*(?::[A-Za-z0-9._-]+|@sha256:[a-fA-F0-9]{64})`)
	containerImageEnvDefault       = regexp.MustCompile(`\$\{[^:}]+:-([^}]+)\}`)
	containerImageRepository       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)
	containerImageTag              = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	containerImageDigest           = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
	terraformAddressPattern        = regexp.MustCompile(`^(?:terraform/)?(?:(?:data\.)?[a-z][a-z0-9]*_[a-z0-9_]*\.[A-Za-z0-9_-]+|module\.[A-Za-z0-9_-]+)$`)
)

var terraformProviderTypePrefixes = []string{
	"aws_",
	"azurerm_",
	"cloudflare_",
	"datadog_",
	"docker_",
	"github_",
	"google_",
	"helm_",
	"kubernetes_",
	"local_",
	"null_",
	"postgresql_",
	"random_",
	"time_",
	"tls_",
	"vault_",
}

func localPathClaimsFromMarkdownLinks(line string, lineNumber int) []extractedClaim {
	claims := []extractedClaim{}
	for _, match := range markdownLinkPattern.FindAllStringSubmatch(line, -1) {
		if localPath := normalizeLocalPathClaim(match[1]); localPath != "" {
			claims = append(claims, extractedClaim{
				claimType:  ClaimTypeLocalPath,
				text:       match[1],
				normalized: localPath,
				line:       lineNumber,
			})
		}
	}
	return claims
}

func normalizeLocalPathClaim(raw string) string {
	text := strings.Trim(strings.TrimSpace(raw), "'\"")
	if text == "" || strings.ContainsAny(text, " \t\n\r") {
		return ""
	}
	if strings.HasPrefix(text, "#") {
		return ""
	}
	if parsed, err := url.Parse(text); err == nil && parsed.Scheme != "" {
		return ""
	}
	if cut := strings.IndexAny(text, "?#"); cut >= 0 {
		text = text[:cut]
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~/") {
		return ""
	}
	cleaned := path.Clean(strings.ReplaceAll(text, "\\", "/"))
	cleaned = strings.TrimPrefix(cleaned, "./")
	if cleaned == "." || cleaned == ".." {
		return ""
	}
	if isGenericLocalPathExample(cleaned) {
		return ""
	}
	if !looksLikeRepoPathClaim(cleaned) {
		return ""
	}
	return cleaned
}

func isGenericLocalPathExample(cleaned string) bool {
	if strings.ContainsAny(cleaned, "*?[]{}<>") {
		return true
	}
	if !strings.Contains(cleaned, "/") {
		return true
	}
	first, _, _ := strings.Cut(cleaned, "/")
	if first == ".." {
		return false
	}
	if strings.HasPrefix(first, ".") && first != ".github" {
		return true
	}
	return !isLikelyRepoPathRoot(first)
}

func isLikelyRepoPathRoot(first string) bool {
	switch strings.ToLower(first) {
	case ".github",
		"apps",
		"chart",
		"charts",
		"deploy",
		"docs",
		"examples",
		"fixtures",
		"go",
		"scripts",
		"specs",
		"src",
		"terraform",
		"testdata",
		"tests":
		return true
	default:
		return false
	}
}

func looksLikeRepoPathClaim(cleaned string) bool {
	lower := strings.ToLower(path.Base(cleaned))
	switch lower {
	case "dockerfile", "chart.yaml", "values.yaml", "kustomization.yaml", "kustomization.yml", "docker-compose.yaml", "docker-compose.yml":
		return true
	}
	switch strings.ToLower(path.Ext(cleaned)) {
	case ".tf", ".tfvars", ".hcl", ".yaml", ".yml", ".json", ".toml":
		return true
	default:
		return false
	}
}

func containerImageClaimsFromLine(line string, lineNumber int) []extractedClaim {
	claims := []extractedClaim{}
	for _, imageRef := range containerImageRefsFromImageDirectives(line) {
		claims = append(claims, extractedClaim{
			claimType:  ClaimTypeContainerImageRef,
			text:       imageRef,
			normalized: imageRef,
			line:       lineNumber,
		})
	}
	return claims
}

// ContainerImageRefsFromText extracts explicit tagged or digested image refs from bounded text.
func ContainerImageRefsFromText(content string) []string {
	refs := map[string]struct{}{}
	for _, line := range strings.Split(content, "\n") {
		for _, ref := range containerImageRefsFromImageDirectives(line) {
			refs[ref] = struct{}{}
		}
		for _, ref := range containerImageRefsFromFromDirective(line) {
			refs[ref] = struct{}{}
		}
	}
	if len(refs) == 0 {
		for _, ref := range containerImageRefsFromToken(content) {
			refs[ref] = struct{}{}
		}
	}
	out := make([]string, 0, len(refs))
	for ref := range refs {
		out = append(out, ref)
	}
	sort.Strings(out)
	return out
}

func containerImageRefsFromImageDirectives(line string) []string {
	refs := []string{}
	for _, match := range containerImageDirectivePattern.FindAllStringSubmatch(line, -1) {
		refs = append(refs, containerImageRefsFromToken(match[1])...)
	}
	return refs
}

func containerImageRefsFromFromDirective(line string) []string {
	match := containerImageFromPattern.FindStringSubmatch(line)
	if len(match) != 2 {
		return nil
	}
	return containerImageRefsFromToken(match[1])
}

func containerImageRefsFromToken(raw string) []string {
	text := strings.TrimSpace(raw)
	if strings.Contains(text, "://") {
		return nil
	}
	defaultMatches := containerImageEnvDefault.FindAllStringSubmatch(text, -1)
	if len(defaultMatches) > 0 {
		defaults := make([]string, 0, len(defaultMatches))
		for _, match := range defaultMatches {
			defaults = append(defaults, match[1])
		}
		text = strings.Join(defaults, "\n")
	}
	refs := []string{}
	for _, match := range containerImageTokenPattern.FindAllString(text, -1) {
		if ref := NormalizeContainerImageRefClaim(match); ref != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

// NormalizeContainerImageRefClaim returns a canonical explicit image ref or an empty string.
func NormalizeContainerImageRefClaim(raw string) string {
	text := strings.Trim(strings.TrimSpace(raw), `"'`)
	text = strings.TrimRight(text, ".,);")
	if text == "" || strings.ContainsAny(text, " \t\n\r") {
		return ""
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return ""
	}
	if strings.ContainsAny(text, "${}") {
		return ""
	}
	if strings.Contains(text, "@sha256:") {
		parts := strings.Split(text, "@sha256:")
		if len(parts) != 2 || !containerImageDigest.MatchString(parts[1]) || !looksLikeImageRepository(parts[0]) {
			return ""
		}
		return parts[0] + "@sha256:" + strings.ToLower(parts[1])
	}
	tagIndex := strings.LastIndex(text, ":")
	slashIndex := strings.LastIndex(text, "/")
	if tagIndex <= slashIndex || tagIndex == len(text)-1 {
		return ""
	}
	repository := text[:tagIndex]
	tag := text[tagIndex+1:]
	if !containerImageTag.MatchString(tag) {
		return ""
	}
	if !strings.Contains(repository, "/") && looksLikeHostPortWithoutPath(repository) {
		return ""
	}
	if !looksLikeImageRepository(repository) {
		return ""
	}
	return text
}

func normalizeInlineContainerImageRefClaim(raw string) string {
	ref := NormalizeContainerImageRefClaim(raw)
	if ref == "" {
		return ""
	}
	repository := ref
	if digestIndex := strings.Index(repository, "@sha256:"); digestIndex >= 0 {
		repository = repository[:digestIndex]
	} else if tagIndex := strings.LastIndex(repository, ":"); tagIndex >= 0 {
		repository = repository[:tagIndex]
	}
	if !strings.Contains(repository, "/") {
		return ""
	}
	if looksLikeFileLineReference(repository) {
		return ""
	}
	return ref
}

func looksLikeHostPortWithoutPath(repository string) bool {
	return strings.EqualFold(repository, "localhost") || strings.Contains(repository, ".")
}

func looksLikeFileLineReference(repository string) bool {
	parts := strings.Split(repository, "/")
	last := parts[len(parts)-1]
	if !strings.Contains(last, ".") {
		return false
	}
	first := parts[0]
	return !strings.Contains(first, ".") && !strings.Contains(first, ":") && !strings.EqualFold(first, "localhost")
}

func looksLikeImageRepository(repository string) bool {
	if repository == "" || strings.HasPrefix(repository, ".") || strings.HasSuffix(repository, ".") {
		return false
	}
	if !containerImageRepository.MatchString(repository) {
		return false
	}
	for i, part := range strings.Split(repository, "/") {
		colon := strings.Count(part, ":")
		if colon == 0 {
			continue
		}
		if i != 0 || colon > 1 {
			return false
		}
		port := part[strings.LastIndex(part, ":")+1:]
		if port == "" || strings.Trim(port, "0123456789") != "" {
			return false
		}
	}
	return true
}

// NormalizeTerraformAddressClaim returns a supported Terraform address claim or an empty string.
func NormalizeTerraformAddressClaim(raw string) string {
	value := strings.TrimSpace(raw)
	value = strings.TrimRight(value, ".,;:")
	if !terraformAddressPattern.MatchString(value) {
		return ""
	}
	value = strings.TrimPrefix(value, "terraform/")
	if strings.HasPrefix(value, "module.") {
		return value
	}
	resourceTypeSource := strings.TrimPrefix(value, "data.")
	dotIdx := strings.Index(resourceTypeSource, ".")
	if dotIdx < 0 {
		return ""
	}
	resourceType := resourceTypeSource[:dotIdx]
	if !looksLikeTerraformProviderResourceType(resourceType) {
		return ""
	}
	return value
}

func looksLikeTerraformProviderResourceType(resourceType string) bool {
	for _, prefix := range terraformProviderTypePrefixes {
		if strings.HasPrefix(resourceType, prefix) {
			return true
		}
	}
	return false
}
