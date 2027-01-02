// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package collectorpack

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdkpack "github.com/eshu-hq/eshu-sdk/collectorpack"
)

func testdataPath(elem ...string) string {
	return filepath.Join(append([]string{"testdata"}, elem...)...)
}

func writePackFile(t *testing.T, dir, name string, body []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func samplePackDigest(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(testdataPath("packs", "pagerduty.yaml"))
	if err != nil {
		t.Fatalf("read sample pack: %v", err)
	}
	p, err := sdkpack.Decode(raw)
	if err != nil {
		t.Fatalf("decode sample pack: %v", err)
	}
	digest, err := p.Digest()
	if err != nil {
		t.Fatalf("digest sample pack: %v", err)
	}
	return digest
}

func TestValidateSingleFileAndJSON(t *testing.T) {
	t.Parallel()

	packPath := testdataPath("packs", "pagerduty.yaml")
	report, err := Validate(ValidateOptions{Path: packPath})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if !report.Valid || len(report.Packs) != 1 {
		t.Fatalf("Validate() report = %+v", report)
	}
	got := report.Packs[0]
	if got.Name != "pagerduty-services" || got.Version != "0.1.0" || got.SourceSystem != "pagerduty" || got.CollectorKind != "pagerduty_pack" {
		t.Fatalf("unexpected pack metadata: %+v", got)
	}
	if got.EndpointCount != 3 || got.MappingCount != 2 {
		t.Fatalf("counts = endpoints %d mappings %d", got.EndpointCount, got.MappingCount)
	}
	if !strings.HasPrefix(got.Digest, "sha256:") || len(got.Digest) != len("sha256:")+64 {
		t.Fatalf("digest = %q, want sha256: plus 64 hex chars", got.Digest)
	}
	if got.Digest != samplePackDigest(t) {
		t.Fatalf("digest = %q, want %q", got.Digest, samplePackDigest(t))
	}

	var textBuf, jsonBuf bytes.Buffer
	if err := RenderValidate(&textBuf, false, report); err != nil {
		t.Fatalf("RenderValidate(text): %v", err)
	}
	if !strings.Contains(textBuf.String(), "VALID ") || !strings.Contains(textBuf.String(), "source=pagerduty") || !strings.Contains(textBuf.String(), "kind=pagerduty_pack") {
		t.Fatalf("text output = %q", textBuf.String())
	}
	if err := RenderValidate(&jsonBuf, true, report); err != nil {
		t.Fatalf("RenderValidate(json): %v", err)
	}
	var decoded ValidateReport
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal json output: %v", err)
	}
	if !decoded.Valid || len(decoded.Packs) != 1 || decoded.Packs[0].Digest != got.Digest {
		t.Fatalf("decoded JSON report = %+v", decoded)
	}
}

func TestValidateDirectorySkipsFixturesCorpusAndCassettes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	raw, err := os.ReadFile(testdataPath("packs", "pagerduty.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writePackFile(t, dir, "pagerduty.yaml", raw)
	writePackFile(t, dir, "cassette-metrics.yaml", raw)
	writePackFile(t, dir, "pagerduty.fixtures.yaml", []byte("schema_version: 1\n"))
	writePackFile(t, dir, "pagerduty.fixtures.json", []byte("{}\n"))
	writePackFile(t, dir, "fixtures.json", []byte("{}\n"))
	writePackFile(t, dir, "corpus.yaml", []byte("schema_version: 1\n"))
	writePackFile(t, dir, "corpus.json", []byte("{}\n"))
	writePackFile(t, dir, "pagerduty.cassette.yaml", []byte("base_url: https://example.invalid\n"))
	writePackFile(t, dir, "pagerduty.cassette.yml", []byte("base_url: https://example.invalid\n"))
	writePackFile(t, dir, "pagerduty.cassette.json", []byte("{}\n"))
	writePackFile(t, dir, "README.md", []byte("ignored"))
	if err := os.Mkdir(filepath.Join(dir, "pagerduty.fixtures"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "cassettes"), 0o750); err != nil {
		t.Fatal(err)
	}
	writePackFile(t, filepath.Join(dir, "cassettes"), "pagerduty-services.yaml", []byte("base_url: https://example.invalid\n"))

	report, err := Validate(ValidateOptions{Path: dir})
	if err != nil {
		t.Fatalf("Validate(dir) error = %v", err)
	}
	if !report.Valid || len(report.Packs) != 2 {
		t.Fatalf("unexpected directory report: %+v", report)
	}
	gotNames := map[string]bool{}
	for _, pack := range report.Packs {
		if pack.Name != "pagerduty-services" {
			t.Fatalf("unexpected pack in directory report: %+v", pack)
		}
		gotNames[filepath.Base(pack.Path)] = true
	}
	if !gotNames["pagerduty.yaml"] || !gotNames["cassette-metrics.yaml"] {
		t.Fatalf("validated files = %v, want pagerduty.yaml and cassette-metrics.yaml", gotNames)
	}

	cassetteDir := filepath.Join(dir, "cassettes")
	if _, err := Validate(ValidateOptions{Path: cassetteDir}); err == nil {
		t.Fatal("expected error when validating a cassettes directory")
	} else if !strings.Contains(err.Error(), "no collector pack files found") {
		t.Fatalf("cassettes directory error = %v, want no collector pack files found", err)
	}
	if _, err := Validate(ValidateOptions{Path: cassetteDir + string(os.PathSeparator) + "."}); err == nil {
		t.Fatal("expected error when validating a cassettes directory via .")
	} else if !strings.Contains(err.Error(), "no collector pack files found") {
		t.Fatalf("cassettes/. error = %v, want no collector pack files found", err)
	}
}

func TestValidateCassettesDotDir(t *testing.T) {
	dir := t.TempDir()
	cassetteDir := filepath.Join(dir, "cassettes")
	if err := os.Mkdir(cassetteDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writePackFile(t, cassetteDir, "pagerduty-services.yaml", []byte("base_url: https://example.invalid\n"))
	t.Chdir(cassetteDir)

	if _, err := Validate(ValidateOptions{Path: "."}); err == nil {
		t.Fatal("expected error when validating a cassettes directory as .")
	} else if !strings.Contains(err.Error(), "no collector pack files found") {
		t.Fatalf("cassettes . error = %v, want no collector pack files found", err)
	}
}

func TestValidateDigestYAMLJSONEquivalence(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(testdataPath("packs", "pagerduty.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := sdkpack.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	yamlPath := writePackFile(t, dir, "pagerduty.yaml", raw)
	jsonPath := writePackFile(t, dir, "pagerduty.json", jsonBytes)

	yamlReport, err := Validate(ValidateOptions{Path: yamlPath})
	if err != nil {
		t.Fatalf("Validate(yaml) error = %v", err)
	}
	jsonReport, err := Validate(ValidateOptions{Path: jsonPath})
	if err != nil {
		t.Fatalf("Validate(json) error = %v", err)
	}
	if yamlReport.Packs[0].Digest != jsonReport.Packs[0].Digest {
		t.Fatalf("yaml digest %q != json digest %q", yamlReport.Packs[0].Digest, jsonReport.Packs[0].Digest)
	}
	if !strings.HasPrefix(yamlReport.Packs[0].Digest, "sha256:") {
		t.Fatalf("digest = %q, want sha256: prefix", yamlReport.Packs[0].Digest)
	}
}

func TestValidateInvalidPacks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		file string
	}{
		{name: "unknown field", file: "unknown-field.yaml"},
		{name: "literal secret", file: "literal-secret.yaml"},
		{name: "unsafe ssrf host", file: "unsafe-host.yaml"},
		{name: "unknown fact kind", file: "unknown-kind.yaml"},
		{name: "bad limits", file: "limit-above-cap.yaml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := testdataPath("invalid", tc.file)
			report, err := Validate(ValidateOptions{Path: path})
			if err == nil || report.Valid {
				t.Fatalf("expected invalid report, got (%+v, %v)", report, err)
			}
			var buf bytes.Buffer
			if renderErr := RenderValidate(&buf, false, report); renderErr != nil {
				t.Fatal(renderErr)
			}
			if !strings.Contains(buf.String(), "INVALID ") {
				t.Fatalf("expected INVALID line, got %q", buf.String())
			}
		})
	}
}

func TestValidateErrors(t *testing.T) {
	t.Parallel()

	t.Run("blank path", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{}); err == nil {
			t.Fatal("expected error for blank path")
		}
	})

	t.Run("missing path", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{Path: filepath.Join(t.TempDir(), "missing.yaml")}); err == nil {
			t.Fatal("expected error for missing path")
		}
	})

	t.Run("empty dir", func(t *testing.T) {
		if _, err := Validate(ValidateOptions{Path: t.TempDir()}); err == nil {
			t.Fatal("expected error for directory with no pack files")
		}
	})

	t.Run("unreadable pack", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "broken.yaml")
		if err := os.Symlink("missing-target.yaml", path); err != nil {
			t.Fatal(err)
		}
		report, err := Validate(ValidateOptions{Path: dir})
		if err == nil || report.Valid {
			t.Fatalf("expected read failure, got (%+v, %v)", report, err)
		}
		if len(report.Packs) != 1 || report.Packs[0].Valid || report.Packs[0].Error == "" {
			t.Fatalf("expected INVALID pack result, got %+v", report)
		}
		if !strings.Contains(report.Packs[0].Error, "read pack:") {
			t.Fatalf("unreadable pack error = %q, want read pack:", report.Packs[0].Error)
		}
		var buf bytes.Buffer
		if renderErr := RenderValidate(&buf, false, report); renderErr != nil {
			t.Fatal(renderErr)
		}
		if !strings.Contains(buf.String(), "INVALID ") {
			t.Fatalf("expected INVALID line, got %q", buf.String())
		}
	})
}

func TestValidateJSONGolden(t *testing.T) {
	t.Parallel()

	report, err := Validate(ValidateOptions{Path: testdataPath("packs", "pagerduty.yaml")})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	var buf bytes.Buffer
	if err := RenderValidate(&buf, true, report); err != nil {
		t.Fatal(err)
	}
	assertGoldenJSON(t, testdataPath("golden", "validate.json"), buf.Bytes())
}

func assertGoldenJSON(t *testing.T, goldenPath string, got []byte) {
	t.Helper()
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden %s: %v", goldenPath, err)
	}
	if !bytes.Equal(bytes.TrimSpace(got), bytes.TrimSpace(want)) {
		t.Fatalf("golden mismatch %s\n got: %s\nwant: %s", goldenPath, got, want)
	}
}
