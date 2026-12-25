// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// ProtocolV1 is the cross-repo wire protocol negotiated with the core
	// `eshu local-host` entrypoint.
	ProtocolV1 = "local-host/v1"
	// ProtocolV1Version is the integer wire version paired with ProtocolV1.
	ProtocolV1Version = 1
	// DefaultProfile is the local query profile requested for one-shot sessions.
	DefaultProfile = "local_authoritative"
	// EnvLocalHostBin names an explicit core `eshu` binary path.
	EnvLocalHostBin = "ESHU_LOCAL_HOST_BIN"

	defaultHandshakeTimeout = 5 * time.Second
	defaultStartupTimeout   = 2 * time.Minute
	defaultShutdownTimeout  = 5 * time.Second
	maxDiscoveryLineBytes   = 64 * 1024
	maxHandshakeStderrBytes = 4 * 1024
	bootstrapBinaryName     = "eshu-bootstrap-index"
)

// HandshakeRecord is the single-line JSON record written to stdout by
// `<core-bin> local-host handshake --protocol local-host/v1`.
type HandshakeRecord struct {
	Protocol string   `json:"protocol"`
	Version  int      `json:"version"`
	Commands []string `json:"commands"`
}

// SessionDiscoveryRecord is the redacted single-line JSON record written to
// stdout by `<core-bin> local-host session --protocol local-host/v1`.
type SessionDiscoveryRecord struct {
	Protocol      string `json:"protocol"`
	Version       int    `json:"version"`
	WorkspaceRoot string `json:"workspace_root"`
	WorkspaceID   string `json:"workspace_id"`
	APIURL        string `json:"api_url"`
	Attached      bool   `json:"attached"`
	Profile       string `json:"profile"`
	GraphBackend  string `json:"graph_backend"`
}

// StartOptions configures core binary resolution and session startup.
type StartOptions struct {
	// WorkspaceRoot is the resolved workspace root passed to core local-host.
	WorkspaceRoot string
	// Profile is the requested query profile. Defaults to DefaultProfile.
	Profile string
	// Stderr receives core local-host startup progress and error output.
	Stderr io.Writer
	// HandshakeTimeout bounds capability probing. Defaults to 5s.
	HandshakeTimeout time.Duration
	// StartupTimeout bounds waiting for the session discovery record. Defaults to 2m.
	StartupTimeout time.Duration
	// ShutdownTimeout bounds graceful shutdown before SIGKILL. Defaults to 5s.
	ShutdownTimeout time.Duration
	// Getenv looks up environment variables. Defaults to os.Getenv.
	Getenv func(string) string
	// LookPath resolves candidate binary names. When nil, ResolveBinary scans
	// PATH entries directly so a core `eshu` shadowed by `eshu-cli` is still found.
	LookPath func(string) (string, error)
	// Executable reports the running binary path for self-exec avoidance.
	// Defaults to os.Executable.
	Executable func() (string, error)
}

// ValidateHandshake checks that rec announces local-host/v1 version 1 with the
// required session and bootstrap-index commands.
func ValidateHandshake(rec HandshakeRecord) error {
	if strings.TrimSpace(rec.Protocol) != ProtocolV1 {
		return fmt.Errorf("unsupported local-host handshake protocol %q; expected %q", rec.Protocol, ProtocolV1)
	}
	if rec.Version != ProtocolV1Version {
		return fmt.Errorf("unsupported local-host handshake version %d; expected %d", rec.Version, ProtocolV1Version)
	}
	for _, required := range []string{"session", "bootstrap-index"} {
		if !slices.Contains(rec.Commands, required) {
			return fmt.Errorf("local-host handshake missing required command %q", required)
		}
	}
	return nil
}

// ValidateDiscoveryRecord verifies that rec matches local-host/v1 version 1 and
// exposes a loopback HTTP api_url (http://127.0.0.1:<port> or http://[::1]:<port>).
func ValidateDiscoveryRecord(rec SessionDiscoveryRecord) (SessionDiscoveryRecord, error) {
	if strings.TrimSpace(rec.Protocol) != ProtocolV1 {
		return SessionDiscoveryRecord{}, fmt.Errorf("unsupported local-host discovery protocol %q; expected %q", rec.Protocol, ProtocolV1)
	}
	if rec.Version != ProtocolV1Version {
		return SessionDiscoveryRecord{}, fmt.Errorf("unsupported local-host discovery version %d; expected %d", rec.Version, ProtocolV1Version)
	}
	normalizedURL, err := validateLoopbackAPIURL(rec.APIURL)
	if err != nil {
		return SessionDiscoveryRecord{}, err
	}
	rec.APIURL = normalizedURL
	return rec, nil
}

func validateLoopbackAPIURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("local-host discovery record missing api_url")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("local-host discovery api_url %q is invalid: %w", trimmed, err)
	}
	if parsed.Scheme != "http" {
		return "", fmt.Errorf("local-host discovery api_url %q must use http scheme", trimmed)
	}
	if parsed.User != nil {
		return "", fmt.Errorf("local-host discovery api_url %q must not contain credentials", trimmed)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("local-host discovery api_url %q must not contain query or fragment", trimmed)
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", fmt.Errorf("local-host discovery api_url %q must not contain a path", trimmed)
	}
	host, portStr, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return "", fmt.Errorf("local-host discovery api_url %q must include an explicit loopback host and port: %w", trimmed, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("local-host discovery api_url %q has invalid port %q", trimmed, portStr)
	}
	ip := net.ParseIP(host)
	if ip == nil || (!ip.Equal(net.ParseIP("127.0.0.1")) && !ip.Equal(net.IPv6loopback)) {
		return "", fmt.Errorf("local-host discovery api_url %q must target loopback 127.0.0.1 or ::1", trimmed)
	}
	return strings.TrimRight(trimmed, "/"), nil
}

// ResolveBinary locates a core `eshu` binary supporting local-host/v1 and
// verifies its capability with `local-host handshake --protocol local-host/v1`.
func ResolveBinary(ctx context.Context, opts StartOptions) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	executable := opts.Executable
	if executable == nil {
		executable = os.Executable
	}
	handshakeTimeout := opts.HandshakeTimeout
	if handshakeTimeout <= 0 {
		handshakeTimeout = defaultHandshakeTimeout
	}
	selfPath, _ := executable()

	if explicit := strings.TrimSpace(getenv(EnvLocalHostBin)); explicit != "" {
		resolved, err := resolveExplicitBinary(explicit, opts.LookPath)
		if err != nil {
			return "", actionableResolveError(fmt.Sprintf("%s=%q could not be resolved: %v", EnvLocalHostBin, explicit, err))
		}
		if sameExecutable(resolved, selfPath) {
			return "", actionableResolveError(fmt.Sprintf("%s=%q points to the running eshu-cli binary (self-exec refused)", EnvLocalHostBin, explicit))
		}
		if err := probeHandshake(ctx, resolved, handshakeTimeout); err != nil {
			return "", actionableResolveError(fmt.Sprintf("%s=%q failed %s handshake: %v", EnvLocalHostBin, resolved, ProtocolV1, err))
		}
		return resolved, nil
	}

	candidates := findPathCandidates(getenv, opts.LookPath, selfPath)
	if len(candidates) == 0 {
		return "", actionableResolveError("no core eshu binary (eshu-core or eshu) found in PATH")
	}

	var failures []string
	for _, candidate := range candidates {
		if err := probeHandshake(ctx, candidate, handshakeTimeout); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", candidate, err))
			continue
		}
		return candidate, nil
	}
	return "", actionableResolveError(fmt.Sprintf("no candidate binary passed %s handshake (%s)", ProtocolV1, strings.Join(failures, "; ")))
}

func actionableResolveError(detail string) error {
	return fmt.Errorf(
		"local runtime auto-start (%s) unavailable: %s; "+
			"pass --service-url <url>, set ESHU_SERVICE_URL, or set %s to a core eshu binary supporting %s",
		ProtocolV1,
		detail,
		EnvLocalHostBin,
		ProtocolV1,
	)
}

func resolveExplicitBinary(explicit string, lookPath func(string) (string, error)) (string, error) {
	if lookPath != nil {
		return lookPath(explicit)
	}
	return exec.LookPath(explicit)
}

func findPathCandidates(getenv func(string) string, lookPath func(string) (string, error), selfPath string) []string {
	var raw []string
	if lookPath != nil {
		for _, name := range []string{"eshu-core", "eshu"} {
			if found, err := lookPath(name); err == nil && strings.TrimSpace(found) != "" {
				raw = append(raw, found)
			}
		}
	} else {
		pathDirs := filepath.SplitList(getenv("PATH"))
		for _, name := range []string{"eshu-core", "eshu"} {
			for _, dir := range pathDirs {
				if dir == "" {
					dir = "."
				}
				candidate := filepath.Join(dir, name)
				if isExecutableFile(candidate) {
					raw = append(raw, candidate)
				}
			}
		}
	}

	seen := make(map[string]struct{}, len(raw))
	candidates := make([]string, 0, len(raw))
	for _, candidate := range raw {
		if sameExecutable(candidate, selfPath) {
			continue
		}
		key := canonicalPath(candidate)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}
	return candidates
}

func probeHandshake(ctx context.Context, binary string, timeout time.Duration) error {
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, binary, "local-host", "handshake", "--protocol", ProtocolV1) // #nosec G204 -- binary is resolved from ESHU_LOCAL_HOST_BIN or PATH; args are fixed protocol literals
	stdout := &limitedBuffer{limit: maxDiscoveryLineBytes + 1}
	stderr := &limitedBuffer{limit: maxHandshakeStderrBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText != "" {
			return fmt.Errorf("handshake command failed: %w (%s)", err, errText)
		}
		return fmt.Errorf("handshake command failed: %w", err)
	}
	if stdout.overflow {
		return fmt.Errorf("handshake stdout exceeded %d bytes", maxDiscoveryLineBytes)
	}
	rec, err := decodeSingleJSON[HandshakeRecord](stdout.Bytes())
	if err != nil {
		return fmt.Errorf("decode handshake JSON: %w", err)
	}
	return ValidateHandshake(rec)
}

func decodeSingleJSON[T any](raw []byte) (T, error) {
	var zero T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return zero, errors.New("empty JSON output")
	}
	var value T
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if err := dec.Decode(&value); err != nil {
		return zero, err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return zero, errors.New("unexpected trailing data after JSON record")
	}
	return value, nil
}

func sameExecutable(candidate, selfPath string) bool {
	if strings.TrimSpace(candidate) == "" || strings.TrimSpace(selfPath) == "" {
		return false
	}
	if canonicalPath(candidate) == canonicalPath(selfPath) {
		return true
	}
	infoA, errA := os.Stat(candidate)
	infoB, errB := os.Stat(selfPath)
	if errA == nil && errB == nil && os.SameFile(infoA, infoB) {
		return true
	}
	return false
}

func canonicalPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

type limitedBuffer struct {
	limit    int
	buf      bytes.Buffer
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		b.overflow = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.buf.Write(p[:remaining])
		b.overflow = true
		return len(p), nil
	}
	_, _ = b.buf.Write(p)
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	return b.buf.Bytes()
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}
