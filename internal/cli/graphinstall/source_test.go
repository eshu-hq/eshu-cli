// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package graphinstall

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeReader(version string) VersionReader {
	return func(binaryPath string) (string, error) { return version, nil }
}

func writeFakeBinary(t *testing.T, dir, name, version string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\necho \"NornicDB " + version + "\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	return path
}

func TestNormalizeInstallSHA256(t *testing.T) {
	good := "ab" + strings.Repeat("cd", 31)
	cases := []struct {
		name     string
		raw      string
		required bool
		want     string
		wantErr  string
	}{
		{"local-empty", "", false, "", ""},
		{"remote-empty-fails-closed", "", true, "", "remote nornicdb sources require --sha256"},
		{"valid", good, true, good, ""},
		{"uppercase-normalizes", strings.ToUpper(good), true, good, ""},
		{"short", "abcd", true, "", "invalid nornicdb source sha256"},
		{"non-hex", strings.Repeat("zz", 32), true, "", "invalid nornicdb source sha256"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeInstallSHA256(tc.raw, tc.required)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("normalize: %v", err)
				}
				if got != tc.want {
					t.Fatalf("got %q, want %q", got, tc.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestIsRemoteInstallSource(t *testing.T) {
	cases := []struct {
		ref  string
		want bool
	}{
		{"http://example.com/n.tar.gz", true},
		{"https://example.com/n.tar.gz", true},
		{"HTTP://example.com/n", true},
		{"/local/path/n", false},
		{"relative/n.tar.gz", false},
		{"file:///local/n.tar.gz", false},
		{"ftp://example.com/n", false},
	}
	for _, tc := range cases {
		if got := isRemoteInstallSource(tc.ref); got != tc.want {
			t.Errorf("isRemoteInstallSource(%q) = %v, want %v", tc.ref, got, tc.want)
		}
	}
}

func TestMaterializeRejectsUnsupportedScheme(t *testing.T) {
	_, _, _, err := materializeInstallSource(t.Context(), "ftp://example.com/n.tar.gz")
	if err == nil || !strings.Contains(err.Error(), "unsupported nornicdb source URL scheme") {
		t.Fatalf("got %v, want unsupported-scheme error", err)
	}
}

func TestMaterializeRejectsMissingAndDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if _, _, _, err := materializeInstallSource(t.Context(), missing); err == nil {
		t.Fatal("want error for a missing source, got nil")
	}
	dir := t.TempDir()
	if _, _, _, err := materializeInstallSource(t.Context(), dir); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("got %v, want is-a-directory error", err)
	}
}

func TestPrepareLocalBinaryVerifiesVersion(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeBinary(t, dir, "nornicdb-headless", "1.0.0")
	prepared, err := prepareInstallSource(t.Context(), bin, "", fakeReader("9.9.9"))
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	defer func() { _ = prepared.Close() }()
	if prepared.SourceKind != sourceLocalBinary {
		t.Fatalf("kind = %q, want local-binary", prepared.SourceKind)
	}
	if prepared.Version != "9.9.9" {
		t.Fatalf("version = %q, want 9.9.9", prepared.Version)
	}
	if !prepared.Headless {
		t.Fatal("managed binary name must mark the source headless")
	}
	// The source checksum covers the file the reader verified.
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatalf("read fake: %v", err)
	}
	sum := sha256.Sum256(raw)
	if prepared.BinarySHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("binary sha = %q, want file digest", prepared.BinarySHA256)
	}
}

func TestPrepareRemoteRequiresSHA256(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("binary-bytes"))
	}))
	defer server.Close()
	if _, err := prepareInstallSource(t.Context(), server.URL+"/n", "", fakeReader("1.0.0")); err == nil ||
		!strings.Contains(err.Error(), "remote nornicdb sources require --sha256") {
		t.Fatalf("got %v, want fail-closed --sha256 error", err)
	}
}

func TestPrepareRemoteEnforcesSHA256(t *testing.T) {
	payload := []byte("downloaded-nornicdb")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	sum := sha256.Sum256(payload)
	good := hex.EncodeToString(sum[:])

	prepared, err := prepareInstallSource(t.Context(), server.URL+"/nornicdb-headless", good, fakeReader("2.0.0"))
	if err != nil {
		t.Fatalf("prepare with correct sha: %v", err)
	}
	_ = prepared.Close()
	if prepared.SourceKind != sourceDownloadedBinary {
		t.Fatalf("kind = %q, want downloaded-binary", prepared.SourceKind)
	}

	rotated := "00" + good[2:]
	if _, err := prepareInstallSource(t.Context(), server.URL+"/nornicdb-headless", rotated, fakeReader("2.0.0")); err == nil ||
		!strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("got %v, want sha256-mismatch error", err)
	}
}

func TestPrepareRemoteRejectsBadStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	sum := strings.Repeat("ab", 32)
	if _, err := prepareInstallSource(t.Context(), server.URL+"/n.tar.gz", sum, fakeReader("1.0")); err == nil ||
		!strings.Contains(err.Error(), "unexpected status") {
		t.Fatalf("got %v, want unexpected-status error", err)
	}
}

func writeTestArchive(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	archivePath := filepath.Join(dir, "nornicdb-headless.tar.gz")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatalf("write header: %v", err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatalf("write body: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return archivePath
}

func TestPrepareArchiveExtractsAllowlistedBinary(t *testing.T) {
	dir := t.TempDir()
	archive := writeTestArchive(t, dir, map[string]string{
		"README.md":            "docs",
		"nested/nornicdb":      "#!/bin/sh\necho non-headless\n",
		"nornicdb-headless":    "#!/bin/sh\necho headless\n",
		"otherdir/evil-binary": "nope",
	})
	prepared, err := prepareInstallSource(t.Context(), archive, "", fakeReader("3.0.0"))
	if err != nil {
		t.Fatalf("prepare archive: %v", err)
	}
	defer func() { _ = prepared.Close() }()
	if prepared.SourceKind != sourceLocalArchive {
		t.Fatalf("kind = %q, want local-archive", prepared.SourceKind)
	}
	if filepath.Base(prepared.LocalBinaryPath) != "nornicdb-headless" {
		t.Fatalf("extracted %q, want the managed binary name", prepared.LocalBinaryPath)
	}
	if !prepared.Headless {
		t.Fatal("extracted managed binary must mark the source headless")
	}
}

// TestDownloadTargetNameRejectsTraversalSegments is the socket-free unit
// proof for alert #18: the name joined under the fresh temp dir can never
// be ".." or carry a separator, whatever the URL path ends with.
func TestDownloadTargetNameRejectsTraversalSegments(t *testing.T) {
	for _, tc := range []struct {
		urlPath string
		want    string
	}{
		{urlPath: "/releases/nornicdb-headless.tar.gz", want: "nornicdb-headless.tar.gz"},
		{urlPath: "/nornicdb-headless", want: "nornicdb-headless"},
		{urlPath: "/..", want: "nornicdb-source"},
		{urlPath: "/a/b/../..", want: "nornicdb-source"},
		{urlPath: "/../outside", want: "outside"},
		{urlPath: "/", want: "nornicdb-source"},
		{urlPath: "", want: "nornicdb-source"},
		{urlPath: "/.", want: "nornicdb-source"},
	} {
		if got := downloadTargetName(tc.urlPath); got != tc.want {
			t.Fatalf("downloadTargetName(%q) = %q, want %q", tc.urlPath, got, tc.want)
		}
	}
}

// TestDownloadInstallSourceKeepsDotDotURLPathInsideTempDir pins code-scanning
// alert #18: a download URL whose final path segment is ".." (plain or
// percent-encoded, both decode to URL.Path "/..") must not turn the download
// target into the parent of the fresh temp directory.
func TestDownloadInstallSourceKeepsDotDotURLPathInsideTempDir(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("candidate binary"))
	}))
	defer server.Close()

	for _, suffix := range []string{"/..", "/%2e%2e"} {
		downloaded, err := downloadInstallSource(t.Context(), server.URL+suffix)
		if err != nil {
			t.Fatalf("downloadInstallSource(%q) error = %v, want nil", suffix, err)
		}
		if filepath.Dir(downloaded) == tempRoot {
			t.Fatalf("downloadInstallSource(%q) path = %q, want a file inside a fresh temp dir under %q", suffix, downloaded, tempRoot)
		}
		if !strings.HasPrefix(downloaded, tempRoot+string(filepath.Separator)) {
			t.Fatalf("downloadInstallSource(%q) path = %q, want containment under %q", suffix, downloaded, tempRoot)
		}
		got, err := os.ReadFile(downloaded)
		if err != nil {
			t.Fatalf("os.ReadFile(%q) error = %v, want nil", downloaded, err)
		}
		if string(got) != "candidate binary" {
			t.Fatalf("downloaded content = %q, want %q", got, "candidate binary")
		}
		if err := os.RemoveAll(filepath.Dir(downloaded)); err != nil {
			t.Fatalf("os.RemoveAll(%q) error = %v, want nil", filepath.Dir(downloaded), err)
		}
	}
}

func TestExtractBinaryFromArchiveKeepsTraversalEntryInsideTempDir(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)

	archive := writeTestArchive(t, t.TempDir(), map[string]string{
		"../../nornicdb-headless": "#!/bin/sh\necho headless\n",
	})
	extracted, name, cleanup, err := extractBinaryFromArchive(archive)
	if err != nil {
		t.Fatalf("extractBinaryFromArchive() error = %v, want nil", err)
	}
	defer func() { _ = cleanup() }()
	if name != managedBinaryName {
		t.Fatalf("extracted name = %q, want %q", name, managedBinaryName)
	}
	if !strings.HasPrefix(extracted, tempRoot+string(filepath.Separator)) {
		t.Fatalf("extracted path = %q, want containment under %q", extracted, tempRoot)
	}
	if filepath.Dir(extracted) == tempRoot {
		t.Fatalf("extracted path = %q, want file inside fresh temp subdir under %q", extracted, tempRoot)
	}
}

func TestPrepareArchiveRefusesOverCapMember(t *testing.T) {
	// Fail-closed install: only the verified artifact bytes may become
	// the managed binary. A member at or over the extraction cap must be
	// refused, never installed as a truncated prefix.
	dir := t.TempDir()
	archive := writeSizedArchive(t, dir, (512<<20)+1)
	if _, err := prepareInstallSource(t.Context(), archive, "", fakeReader("3.0.0")); err == nil ||
		!strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("got %v, want over-cap refusal", err)
	}
}

func TestPrepareArchiveRefusesExactCapMember(t *testing.T) {
	// The meets-or-exceeds boundary: a member of exactly the cap size is
	// indistinguishable from a truncated longer member (LimitReader
	// reports no error for either), so it must be refused too. A `>`
	// instead of `>=` in the check would install it and fail this test.
	dir := t.TempDir()
	archive := writeSizedArchive(t, dir, 512<<20)
	if _, err := prepareInstallSource(t.Context(), archive, "", fakeReader("3.0.0")); err == nil ||
		!strings.Contains(err.Error(), "meets or exceeds") {
		t.Fatalf("got %v, want exact-cap refusal", err)
	}
}

// writeSizedArchive stages a managed-binary member of exactly size bytes,
// streamed in chunks so no giant buffer is held.
func writeSizedArchive(t *testing.T, dir string, size int64) string {
	t.Helper()
	overCap := size
	archivePath := filepath.Join(dir, "nornicdb-headless.tar.gz")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "nornicdb-headless", Mode: 0o755, Size: overCap, Typeflag: tar.TypeReg}); err != nil {
		t.Fatalf("write header: %v", err)
	}
	chunk := make([]byte, 1<<20)
	for written := int64(0); written < overCap; {
		n := int64(len(chunk))
		if written+n > overCap {
			n = overCap - written
		}
		if _, err := tw.Write(chunk[:n]); err != nil {
			t.Fatalf("write body: %v", err)
		}
		written += n
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return archivePath
}

func TestPrepareArchiveWithoutBinaryFails(t *testing.T) {
	dir := t.TempDir()
	archive := writeTestArchive(t, dir, map[string]string{"README.md": "docs"})
	if _, err := prepareInstallSource(t.Context(), archive, "", fakeReader("3.0.0")); err == nil ||
		!strings.Contains(err.Error(), "did not contain a usable NornicDB binary") {
		t.Fatalf("got %v, want missing-binary error", err)
	}
}

func TestPreparePackageIsDarwinOnly(t *testing.T) {
	oldGOOS := packageGOOS
	packageGOOS = "linux"
	t.Cleanup(func() { packageGOOS = oldGOOS })
	// The source must exist: stat runs before the darwin gate, exactly as
	// in the core pipeline, so a missing path reports stat, not darwin.
	pkg := filepath.Join(t.TempDir(), "NornicDB.pkg")
	if err := os.WriteFile(pkg, []byte("pkg"), 0o644); err != nil {
		t.Fatalf("stage pkg: %v", err)
	}
	if _, err := prepareInstallSource(t.Context(), pkg, "", fakeReader("1.0")); err == nil ||
		!strings.Contains(err.Error(), "only supported on darwin") {
		t.Fatalf("got %v, want darwin-only error", err)
	}
}

func TestPrepareFileURLStripsScheme(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeBinary(t, dir, "nornicdb-headless", "1.0.0")
	prepared, err := prepareInstallSource(t.Context(), "file://"+bin, "", fakeReader("4.0.0"))
	if err != nil {
		t.Fatalf("prepare file:// source: %v", err)
	}
	_ = prepared.Close()
	if prepared.SourceKind != sourceLocalBinary {
		t.Fatalf("kind = %q, want local-binary", prepared.SourceKind)
	}
}

func TestPreparePropagatesVersionFailure(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeBinary(t, dir, "nornicdb-headless", "1.0.0")
	failing := VersionReader(func(binaryPath string) (string, error) { return "", errFakeVersion })
	if _, err := prepareInstallSource(t.Context(), bin, "", failing); err == nil ||
		!strings.Contains(err.Error(), "verify nornicdb source binary") {
		t.Fatalf("got %v, want verify error", err)
	}
}

var errFakeVersion = errSentinel("fake version failure")

type errSentinel string

func (e errSentinel) Error() string { return string(e) }
