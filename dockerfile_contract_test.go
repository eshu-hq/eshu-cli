// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Contract test for the container image build (Refs eshu-hq/eshu-cli#82):
// the Dockerfile must cross-compile for the target platform and stamp
// buildinfo.Version from the VERSION build-arg, and image-publish.yml must
// build both linux/amd64 and linux/arm64 while passing VERSION through.
// Stdlib-only so the root contract tests stay dependency-free.
package ciworkflow

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const versionStampSymbol = "github.com/eshu-hq/eshu-sdk/runtimecontract/buildinfo.Version"

// buildStage returns the Dockerfile build stage: the stripped content after
// `AS build` up to the next stage's FROM. Stage-scoped assertions run
// against this slice, so hoisting an ARG above the build FROM fails the
// test instead of silently passing on whole-file text.
func buildStage(t *testing.T, docker string) string {
	t.Helper()

	const marker = " AS build"
	start := strings.Index(docker, marker)
	if start < 0 {
		t.Fatal("Dockerfile lost its AS build stage")
	}
	stage := docker[start+len(marker):]
	if end := strings.Index(stage, "\nFROM "); end >= 0 {
		stage = stage[:end]
	}
	return stage
}

// TestDockerfileCrossCompilesAndStampsVersion pins the executable shape of
// the Dockerfile build stage: a VERSION arg defaulting to dev, a
// BUILDPLATFORM builder that cross-compiles with TARGETOS/TARGETARCH, and
// a linker stamp of buildinfo.Version from ${VERSION}. The ARGs and the
// stamp are scoped to the build stage, so moving one above the build FROM
// fails (Refs eshu-hq/eshu-cli#82 review P3).
func TestDockerfileCrossCompilesAndStampsVersion(t *testing.T) {
	t.Parallel()

	docker := stripComments(readFile(t, "Dockerfile"))
	stage := buildStage(t, docker)
	for _, want := range []string{
		"ARG VERSION=dev",
		"ARG TARGETOS=linux",
		"ARG TARGETARCH",
		"-X " + versionStampSymbol + "=${VERSION}",
	} {
		if !strings.Contains(stage, want) {
			t.Errorf("Dockerfile build stage lost %q: cross-compile or version-stamp contract broke (Refs eshu-hq/eshu-cli#82)", want)
		}
	}
	for _, want := range []string{
		"--platform=$BUILDPLATFORM",
		"GOOS=${TARGETOS}",
		"GOARCH=${TARGETARCH}",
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

// TestVersionStampLdflagsTakesEffect verifies that building ./cmd/eshu with
// the Dockerfile's -ldflags -X stamp updates buildinfo.Version in the compiled
// binary and surfaces through `eshu version` (Refs eshu-hq/eshu-cli#100).
func TestVersionStampLdflagsTakesEffect(t *testing.T) {
	t.Parallel()

	const wantVersion = "v0.0.0-test"
	binPath := filepath.Join(t.TempDir(), "eshu")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}

	buildCmd := exec.CommandContext(
		t.Context(),
		"go",
		"build",
		"-ldflags",
		"-X "+versionStampSymbol+"="+wantVersion,
		"-o",
		binPath,
		"./cmd/eshu",
	)
	buildCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/eshu with version ldflags failed: %v\n%s", err, out)
	}

	versionCmd := exec.CommandContext(t.Context(), binPath, "version")
	out, err := versionCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s version failed: %v\n%s", binPath, err, out)
	}
	want := "Eshu " + wantVersion
	if !strings.Contains(string(out), want) {
		t.Fatalf("eshu version output = %q, want substring %q", string(out), want)
	}
}
