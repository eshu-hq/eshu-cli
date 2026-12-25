// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localhost

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStartSession_LifecycleBootstrapAndStdinEOFCleanup(t *testing.T) {
	dir := t.TempDir()
	workspace := filepath.Join(dir, "repo")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	closedMarker := filepath.Join(dir, "closed.marker")
	bootstrapArgsFile := filepath.Join(dir, "bootstrap.args")
	bootstrapEnvFile := filepath.Join(dir, "bootstrap.env")

	fakeCore := writeFakeCoreScript(t, dir, "fake-eshu-core", fmt.Sprintf(`
case "$1:$2" in
  local-host:handshake)
    printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
    exit 0
    ;;
  local-host:session)
    echo "starting local host..." >&2
    printf '{"protocol":"local-host/v1","version":1,"workspace_root":"%s","workspace_id":"ws-123","api_url":"http://127.0.0.1:45678","attached":false,"profile":"local_authoritative","graph_backend":"neo4j"}\n'
    cat >/dev/null || true
    touch "%s"
    exit 0
    ;;
  local-host:bootstrap-index)
    printf '%%s\n' "$@" > "%s"
    printf '%%s\n' "${ESHU_FILESYSTEM_DIRECT:-}" > "%s"
    echo "bootstrap stdout line"
    echo "bootstrap stderr line" >&2
    exit 0
    ;;
  *)
    echo "unexpected args: $*" >&2
    exit 2
    ;;
esac
`, workspace, closedMarker, bootstrapArgsFile, bootstrapEnvFile))

	var stderr bytes.Buffer
	session, err := StartSession(context.Background(), StartOptions{
		WorkspaceRoot: workspace,
		Stderr:        &stderr,
		Getenv: func(k string) string {
			if k == EnvLocalHostBin {
				return fakeCore
			}
			return ""
		},
		Executable: func() (string, error) { return "/nonexistent/eshu-cli", nil },
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if session.APIURL != "http://127.0.0.1:45678" {
		t.Fatalf("APIURL = %q", session.APIURL)
	}
	if session.WorkspaceRoot != workspace || session.WorkspaceID != "ws-123" {
		t.Fatalf("workspace = (%q, %q)", session.WorkspaceRoot, session.WorkspaceID)
	}
	if session.CoreBinary != fakeCore || session.Attached || session.Profile != DefaultProfile || session.GraphBackend != "neo4j" {
		t.Fatalf("unexpected session metadata: %+v", session)
	}

	var nilCtx context.Context
	var bootOut, bootErr bytes.Buffer
	err = session.RunBootstrap(
		nilCtx,
		"/ignored/binary",
		[]string{"eshu-bootstrap-index", "--path", workspace, "--force"},
		append(os.Environ(), "ESHU_FILESYSTEM_DIRECT=true"),
		&bootOut,
		&bootErr,
	)
	if err != nil {
		t.Fatalf("RunBootstrap: %v", err)
	}
	if !strings.Contains(bootOut.String(), "bootstrap stdout line") {
		t.Fatalf("bootOut = %q", bootOut.String())
	}
	if !strings.Contains(bootErr.String(), "bootstrap stderr line") {
		t.Fatalf("bootErr = %q", bootErr.String())
	}
	gotArgsBytes, err := os.ReadFile(bootstrapArgsFile)
	if err != nil {
		t.Fatal(err)
	}
	gotArgs := strings.Split(strings.TrimSpace(string(gotArgsBytes)), "\n")
	wantArgs := []string{"local-host", "bootstrap-index", "--protocol", ProtocolV1, workspace, "--", "--path", workspace, "--force"}
	if strings.Join(gotArgs, "|") != strings.Join(wantArgs, "|") {
		t.Fatalf("bootstrap args = %v, want %v", gotArgs, wantArgs)
	}
	gotEnv, err := os.ReadFile(bootstrapEnvFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(gotEnv)) != "true" {
		t.Fatalf("ESHU_FILESYSTEM_DIRECT = %q, want true", string(gotEnv))
	}

	// Close triggers stdin EOF cleanup and is idempotent.
	if err := session.Close(); err != nil {
		t.Fatalf("Close first call: %v", err)
	}
	if !strings.Contains(stderr.String(), "starting local host...") {
		t.Fatalf("stderr = %q, want startup progress", stderr.String())
	}
	if _, err := os.Stat(closedMarker); err != nil {
		t.Fatalf("expected child to observe stdin EOF and touch marker: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Close second call: %v", err)
	}
}

func TestStartSession_RejectsInvalidRecordsAndStopsChild(t *testing.T) {
	cases := []struct {
		name        string
		sessionBody string
		wantErr     string
	}{
		{
			name: "non-loopback api_url",
			sessionBody: `
echo $$ > "$PID_FILE"
printf '{"protocol":"local-host/v1","version":1,"workspace_root":"/tmp","workspace_id":"ws","api_url":"http://10.0.0.5:8080","attached":false,"profile":"local_authoritative","graph_backend":"neo4j"}\n'
exec sleep 30
`,
			wantErr: "must target loopback",
		},
		{
			name: "bad protocol",
			sessionBody: `
echo $$ > "$PID_FILE"
printf '{"protocol":"local-host/v9","version":1,"workspace_root":"/tmp","workspace_id":"ws","api_url":"http://127.0.0.1:8080"}\n'
exec sleep 30
`,
			wantErr: "unsupported local-host discovery protocol",
		},
		{
			name: "malformed json",
			sessionBody: `
echo $$ > "$PID_FILE"
printf 'not-json\n'
exec sleep 30
`,
			wantErr: "decode local-host session discovery record",
		},
		{
			name: "oversized discovery line",
			sessionBody: `
echo $$ > "$PID_FILE"
head -c 70000 /dev/zero | tr '\0' 'x'
printf '\n'
exec sleep 30
`,
			wantErr: "exceeds",
		},
		{
			name: "child crashes before emitting",
			sessionBody: `
echo "boom" >&2
exit 3
`,
			wantErr: "exited before emitting discovery record",
		},
		{
			name: "child closes stdout without newline",
			sessionBody: `
printf '{"protocol":"local-host/v1"}'
exit 0
`,
			wantErr: "closed stdout before newline-terminated discovery record",
		},
		{
			name: "startup timeout",
			sessionBody: `
echo $$ > "$PID_FILE"
exec sleep 30
`,
			wantErr: "wait for local-host session discovery record",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pidFile := filepath.Join(dir, "child.pid")
			script := writeFakeCoreScript(t, dir, "fake-core", fmt.Sprintf(`
PID_FILE="%s"
case "$1:$2" in
  local-host:handshake)
    printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
    exit 0
    ;;
  local-host:session)
%s
    ;;
esac
`, pidFile, tc.sessionBody))

			_, err := StartSession(context.Background(), StartOptions{
				WorkspaceRoot:   dir,
				StartupTimeout:  250 * time.Millisecond,
				ShutdownTimeout: 500 * time.Millisecond,
				Getenv: func(k string) string {
					if k == EnvLocalHostBin {
						return script
					}
					return ""
				},
				Executable: func() (string, error) { return "/nonexistent/eshu-cli", nil },
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("StartSession err = %v, want substring %q", err, tc.wantErr)
			}

			// Verify child process was stopped and is no longer alive.
			if pidBytes, readErr := os.ReadFile(pidFile); readErr == nil {
				pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
				if convErr == nil && pid > 0 {
					if sigErr := syscall.Kill(pid, 0); sigErr == nil {
						t.Fatalf("leaked child process pid %d after StartSession failure", pid)
					}
				}
			}
		})
	}
}

func TestSession_CloseSIGTERMAndSIGKILLFallback(t *testing.T) {
	t.Run("ignores stdin EOF and exits on SIGTERM", func(t *testing.T) {
		dir := t.TempDir()
		script := writeFakeCoreScript(t, dir, "sigterm-core", `
case "$1:$2" in
  local-host:handshake)
    printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
    exit 0
    ;;
  local-host:session)
    printf '{"protocol":"local-host/v1","version":1,"workspace_root":"/tmp","workspace_id":"ws","api_url":"http://127.0.0.1:41235"}\n'
    exec sleep 30
    ;;
esac
`)
		session, err := StartSession(context.Background(), StartOptions{
			WorkspaceRoot:   dir,
			ShutdownTimeout: 2 * time.Second,
			Getenv: func(k string) string {
				if k == EnvLocalHostBin {
					return script
				}
				return ""
			},
			Executable: func() (string, error) { return "/nonexistent/eshu-cli", nil },
		})
		if err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		if err := session.Close(); err != nil {
			t.Fatalf("Close with SIGTERM: %v", err)
		}
	})

	t.Run("ignores SIGTERM and falls back to SIGKILL", func(t *testing.T) {
		dir := t.TempDir()
		script := writeFakeCoreScript(t, dir, "sigkill-core", `
case "$1:$2" in
  local-host:handshake)
    printf '{"protocol":"local-host/v1","version":1,"commands":["handshake","session","bootstrap-index"]}\n'
    exit 0
    ;;
  local-host:session)
    trap '' TERM
    printf '{"protocol":"local-host/v1","version":1,"workspace_root":"/tmp","workspace_id":"ws","api_url":"http://127.0.0.1:41236"}\n'
    while true; do :; done
    ;;
esac
`)
		session, err := StartSession(context.Background(), StartOptions{
			WorkspaceRoot:   dir,
			ShutdownTimeout: 200 * time.Millisecond,
			Getenv: func(k string) string {
				if k == EnvLocalHostBin {
					return script
				}
				return ""
			},
			Executable: func() (string, error) { return "/nonexistent/eshu-cli", nil },
		})
		if err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		err = session.Close()
		if err == nil || !strings.Contains(err.Error(), "killed") {
			t.Fatalf("Close err = %v, want killed timeout error", err)
		}
	})
}

func TestSession_GuardsAndBootstrapFailure(t *testing.T) {
	var nilSession *Session
	if err := nilSession.Close(); err != nil {
		t.Fatalf("nil Close: %v", err)
	}
	if err := nilSession.RunBootstrap(context.Background(), "", nil, nil, nil, nil); err == nil {
		t.Fatal("expected error from nil RunBootstrap")
	}
	if _, err := StartSession(context.Background(), StartOptions{WorkspaceRoot: "  "}); err == nil {
		t.Fatal("expected error for empty workspace root")
	}

	// Non-matching arg0 is forwarded verbatim, and child exit errors propagate.
	dir := t.TempDir()
	failCore := writeFakeCoreScript(t, dir, "fail-boot", `exit 7`)
	s := &Session{CoreBinary: failCore, WorkspaceRoot: dir}
	err := s.RunBootstrap(context.Background(), "", []string{"--path", dir}, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "local-host bootstrap-index") {
		t.Fatalf("RunBootstrap failure = %v, want wrapped error", err)
	}
	if got := trimBootstrapArg0(nil); got != nil {
		t.Fatalf("trimBootstrapArg0(nil) = %v, want nil", got)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close without child: %v", err)
	}
}
