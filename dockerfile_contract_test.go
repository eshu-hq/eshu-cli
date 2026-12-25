// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Contract test for the container image build (Refs eshu-hq/eshu-cli#82):
// the Dockerfile must cross-compile for the target platform and stamp
// buildinfo.Version from the VERSION build-arg, and image-publish.yml must
// build both linux/amd64 and linux/arm64 while passing VERSION through.
// Plain string reads so the module stays dependency-free.
package ciworkflow

import (
	"strings"
	"testing"
)

// TestDockerfileCrossCompilesAndStampsVersion pins the executable shape of
// the Dockerfile build stage: a VERSION arg defaulting to dev, a
// BUILDPLATFORM builder that cross-compiles with TARGETOS/TARGETARCH, and
// a linker stamp of buildinfo.Version from ${VERSION}.
func TestDockerfileCrossCompilesAndStampsVersion(t *testing.T) {
	t.Parallel()

	docker := stripComments(readFile(t, "Dockerfile"))
	for _, want := range []string{
		"ARG VERSION=dev",
		"ARG TARGETOS=",
		"ARG TARGETARCH",
		"--platform=$BUILDPLATFORM",
		"GOOS=${TARGETOS}",
		"GOARCH=${TARGETARCH}",
		"-X github.com/eshu-hq/eshu-cli/internal/buildinfo.Version=${VERSION}",
	} {
		if !strings.Contains(docker, want) {
			t.Errorf("Dockerfile lost %q: cross-compile or version-stamp contract broke (Refs eshu-hq/eshu-cli#82)", want)
		}
	}
}

// TestImagePublishBuildsMultiArchWithVersion pins the image-publish
// executable shape: a VERSION output that matches release.yml (tag name on
// tags, short SHA otherwise), a multi-arch platform list, and a VERSION
// build-arg on the docker build-push step.
func TestImagePublishBuildsMultiArchWithVersion(t *testing.T) {
	t.Parallel()

	workflow := stripComments(readFile(t, ".github/workflows/image-publish.yml"))
	for _, want := range []string{
		"platforms: linux/amd64,linux/arm64",
		"build-args:",
		"VERSION=${{ steps.version.outputs.version }}",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("image-publish.yml lost %q: multi-arch or version contract broke (Refs eshu-hq/eshu-cli#82)", want)
		}
	}
	if !strings.Contains(workflow, "id: version") {
		t.Error(`image-publish.yml lost the "id: version" step that stamps VERSION`)
	}
	// The VERSION value must match release.yml: tag name on tags, the
	// 12-char short SHA otherwise.
	for _, want := range []string{
		`VERSION="${GITHUB_REF_NAME}"`,
		`VERSION="${GITHUB_SHA::12}"`,
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("image-publish.yml VERSION step drifted from release.yml: lost %q", want)
		}
	}
}
