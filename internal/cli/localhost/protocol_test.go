// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localhost

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func writeFakeCoreScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	content := "#!/bin/sh\nset -eu\n" + body + "\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatalf("write fake core script %s: %v", path, err)
	}
	return path
}

func TestValidateHandshake(t *testing.T) {
	valid := HandshakeRecord{
		Protocol: ProtocolV1,
		Version:  ProtocolV1Version,
		Commands: []string{"handshake", "session", "bootstrap-index"},
	}
	if err := ValidateHandshake(valid); err != nil {
		t.Fatalf("valid handshake rejected: %v", err)
	}

	cases := []struct {
		name string
		rec  HandshakeRecord
		want string
	}{
		{
			name: "wrong protocol",
			rec:  HandshakeRecord{Protocol: "local-host/v2", Version: 1, Commands: []string{"session", "bootstrap-index"}},
			want: "unsupported local-host handshake protocol",
		},
		{
			name: "wrong version",
			rec:  HandshakeRecord{Protocol: ProtocolV1, Version: 2, Commands: []string{"session", "bootstrap-index"}},
			want: "unsupported local-host handshake version",
		},
		{
			name: "missing session command",
			rec:  HandshakeRecord{Protocol: ProtocolV1, Version: 1, Commands: []string{"handshake", "bootstrap-index"}},
			want: `missing required command "session"`,
		},
		{
			name: "missing bootstrap-index command",
			rec:  HandshakeRecord{Protocol: ProtocolV1, Version: 1, Commands: []string{"handshake", "session"}},
			want: `missing required command "bootstrap-index"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateHandshake(tc.rec)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateHandshake = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestValidateDiscoveryRecord(t *testing.T) {
	okCases := []struct {
		name    string
		apiURL  string
		wantURL string
	}{
		{"ipv4 loopback", "http://127.0.0.1:41234", "http://127.0.0.1:41234"},
		{"ipv4 trailing slash", "http://127.0.0.1:41234/", "http://127.0.0.1:41234"},
		{"ipv6 loopback", "http://[::1]:41234", "http://[::1]:41234"},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateDiscoveryRecord(SessionDiscoveryRecord{
				Protocol: ProtocolV1,
				Version:  ProtocolV1Version,
				APIURL:   tc.apiURL,
			})
			if err != nil {
				t.Fatalf("ValidateDiscoveryRecord(%q) err = %v", tc.apiURL, err)
			}
			if got.APIURL != tc.wantURL {
				t.Fatalf("APIURL = %q, want %q", got.APIURL, tc.wantURL)
			}
		})
	}

	badCases := []struct {
		name string
		rec  SessionDiscoveryRecord
		want string
	}{
		{
			name: "bad protocol",
			rec:  SessionDiscoveryRecord{Protocol: "other", Version: 1, APIURL: "http://127.0.0.1:8080"},
			want: "unsupported local-host discovery protocol",
		},
		{
			name: "bad version",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 9, APIURL: "http://127.0.0.1:8080"},
			want: "unsupported local-host discovery version",
		},
		{
			name: "empty api_url",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: ""},
			want: "missing api_url",
		},
		{
			name: "https rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "https://127.0.0.1:8080"},
			want: "must use http scheme",
		},
		{
			name: "userinfo rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://user@127.0.0.1:8080"},
			want: "must not contain credentials",
		},
		{
			name: "query rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://127.0.0.1:8080?x=1"},
			want: "must not contain query or fragment",
		},
		{
			name: "path rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://127.0.0.1:8080/api"},
			want: "must not contain a path",
		},
		{
			name: "missing port rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://127.0.0.1"},
			want: "explicit loopback host and port",
		},
		{
			name: "port zero rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://127.0.0.1:0"},
			want: "invalid port",
		},
		{
			name: "remote host rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://192.168.1.10:8080"},
			want: "must target loopback",
		},
		{
			name: "hostname rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://localhost:8080"},
			want: "must target loopback",
		},
		{
			name: "wildcard rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://0.0.0.0:8080"},
			want: "must target loopback",
		},
		{
			name: "invalid url rejected",
			rec:  SessionDiscoveryRecord{Protocol: ProtocolV1, Version: 1, APIURL: "http://[::1:8080"},
			want: "is invalid",
		},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateDiscoveryRecord(tc.rec); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateDiscoveryRecord = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestResolveBinary_ExplicitEnvAndFailures(t *testing.T) {
	dir := t.TempDir()
	goodBin := writeFakeCoreScript(t, dir, "core-good", `
if [ "$1" = "local-host" ] && [ "$2" = "handshake" ] && [ "$3" = "--protocol" ] && [ "$4" = "local-host/v1" ]; then
  printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
  exit 0
fi
exit 1
`)
	badProtoBin := writeFakeCoreScript(t, dir, "core-bad-proto", `
printf '{"protocol":"local-host/v0","version":1,"commands":["session","bootstrap-index"]}\n'
`)
	stderrFailBin := writeFakeCoreScript(t, dir, "core-fail", `
echo "unknown subcommand local-host" >&2
exit 2
`)
	overflowBin := writeFakeCoreScript(t, dir, "core-overflow", `
head -c 70000 /dev/zero | tr '\0' 'a'
`)
	trailingBin := writeFakeCoreScript(t, dir, "core-trailing", `
printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]} trailing\n'
`)
	emptyBin := writeFakeCoreScript(t, dir, "core-empty", `exit 0`)

	t.Run("explicit env succeeds", func(t *testing.T) {
		got, err := ResolveBinary(context.Background(), StartOptions{
			Getenv: func(k string) string {
				if k == EnvLocalHostBin {
					return goodBin
				}
				return ""
			},
			Executable: func() (string, error) { return "/nonexistent/eshu-cli", nil },
		})
		if err != nil {
			t.Fatalf("ResolveBinary: %v", err)
		}
		if got != goodBin {
			t.Fatalf("got %q, want %q", got, goodBin)
		}
	})

	t.Run("explicit env self-exec refused", func(t *testing.T) {
		symlink := filepath.Join(dir, "self-link")
		if err := os.Symlink(goodBin, symlink); err != nil {
			t.Fatal(err)
		}
		_, err := ResolveBinary(context.Background(), StartOptions{
			Getenv: func(k string) string {
				if k == EnvLocalHostBin {
					return symlink
				}
				return ""
			},
			Executable: func() (string, error) { return goodBin, nil },
		})
		if err == nil || !strings.Contains(err.Error(), "self-exec refused") {
			t.Fatalf("got err %v, want self-exec refused", err)
		}
	})

	t.Run("explicit env missing binary", func(t *testing.T) {
		_, err := ResolveBinary(context.Background(), StartOptions{
			Getenv: func(k string) string {
				if k == EnvLocalHostBin {
					return filepath.Join(dir, "missing")
				}
				return ""
			},
		})
		if err == nil || !strings.Contains(err.Error(), "--service-url") || !strings.Contains(err.Error(), EnvLocalHostBin) {
			t.Fatalf("got err %v, want actionable error", err)
		}
	})

	for _, tc := range []struct {
		name string
		bin  string
		want string
	}{
		{"bad protocol", badProtoBin, "unsupported local-host handshake protocol"},
		{"command exit error", stderrFailBin, "unknown subcommand local-host"},
		{"stdout overflow", overflowBin, "exceeded"},
		{"trailing json", trailingBin, "unexpected trailing data"},
		{"empty json", emptyBin, "empty JSON output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveBinary(context.Background(), StartOptions{
				Getenv: func(k string) string {
					if k == EnvLocalHostBin {
						return tc.bin
					}
					return ""
				},
				Executable:       func() (string, error) { return "/nonexistent/eshu-cli", nil },
				HandshakeTimeout: 2 * time.Second,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestResolveBinary_PathLookupAndSelfAvoidance(t *testing.T) {
	firstDir := t.TempDir()
	secondDir := t.TempDir()

	// Put a fake "self" eshu binary in firstDir that fails if ever invoked.
	selfBin := writeFakeCoreScript(t, firstDir, "eshu", `
echo "self-exec must not happen" >&2
exit 99
`)
	// Put a real-behaving core eshu binary in secondDir.
	coreBin := writeFakeCoreScript(t, secondDir, "eshu", `
printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
`)

	pathValue := firstDir + string(os.PathListSeparator) + secondDir
	var nilCtx context.Context
	got, err := ResolveBinary(nilCtx, StartOptions{
		Getenv: func(k string) string {
			if k == "PATH" {
				return pathValue
			}
			return ""
		},
		Executable: func() (string, error) { return selfBin, nil },
	})
	if err != nil {
		t.Fatalf("ResolveBinary skipped self and found second eshu: %v", err)
	}
	if got != coreBin {
		t.Fatalf("got %q, want %q", got, coreBin)
	}

	// eshu-core takes precedence over eshu.
	coreNamedBin := writeFakeCoreScript(t, firstDir, "eshu-core", `
printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
`)
	got, err = ResolveBinary(context.Background(), StartOptions{
		Getenv: func(k string) string {
			if k == "PATH" {
				return pathValue
			}
			return ""
		},
		Executable: func() (string, error) { return selfBin, nil },
	})
	if err != nil {
		t.Fatalf("ResolveBinary eshu-core: %v", err)
	}
	if got != coreNamedBin {
		t.Fatalf("got %q, want %q", got, coreNamedBin)
	}

	// Custom LookPath seam with duplicate resolution still works.
	got, err = ResolveBinary(context.Background(), StartOptions{
		Getenv: func(string) string { return "" },
		LookPath: func(name string) (string, error) {
			if name == "eshu-core" {
				return coreNamedBin, nil
			}
			return coreNamedBin, nil
		},
		Executable: func() (string, error) { return selfBin, nil },
	})
	if err != nil || got != coreNamedBin {
		t.Fatalf("custom LookPath got (%q, %v), want (%q, nil)", got, err, coreNamedBin)
	}

	// Empty PATH returns actionable error mentioning --service-url, ESHU_SERVICE_URL, and ESHU_LOCAL_HOST_BIN.
	_, err = ResolveBinary(context.Background(), StartOptions{
		Getenv:     func(string) string { return "" },
		Executable: func() (string, error) { return selfBin, nil },
	})
	if err == nil {
		t.Fatal("expected error with empty PATH")
	}
	for _, want := range []string{"local-host/v1", "--service-url", "ESHU_SERVICE_URL", EnvLocalHostBin} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}

	// Candidate on PATH that fails handshake returns actionable failure summary.
	failDir := t.TempDir()
	_ = writeFakeCoreScript(t, failDir, "eshu", `exit 1`)
	_, err = ResolveBinary(context.Background(), StartOptions{
		Getenv: func(k string) string {
			if k == "PATH" {
				return failDir
			}
			return ""
		},
		Executable: func() (string, error) { return selfBin, nil },
	})
	if err == nil || !strings.Contains(err.Error(), "no candidate binary passed") {
		t.Fatalf("got err %v, want handshake failure summary", err)
	}
}

func TestDirectImportsMatchREADME(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	fset := token.NewFileSet()
	importSet := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range file.Imports {
			importSet[strings.Trim(imp.Path.Value, `"`)] = true
		}
	}
	var got []string
	for p := range importSet {
		got = append(got, p)
	}
	sort.Strings(got)

	readmeBytes, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := string(readmeBytes)
	const beginMarker = "<!-- imports:begin -->"
	const endMarker = "<!-- imports:end -->"
	start := strings.Index(readme, beginMarker)
	end := strings.Index(readme, endMarker)
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("README.md missing %s..%s markers", beginMarker, endMarker)
	}
	section := readme[start+len(beginMarker) : end]
	var documented []string
	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- `") || !strings.HasSuffix(line, "`") {
			continue
		}
		documented = append(documented, strings.TrimSuffix(strings.TrimPrefix(line, "- `"), "`"))
	}
	sort.Strings(documented)
	if strings.Join(got, ",") != strings.Join(documented, ",") {
		t.Fatalf("README.md imports = %v, actual Go imports = %v", documented, got)
	}
}
