// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localhost

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Session owns one running `<core-bin> local-host session` child process.
// Callers must invoke Close when finished; Close is safe to call multiple times.
type Session struct {
	APIURL        string
	WorkspaceRoot string
	WorkspaceID   string
	CoreBinary    string
	Attached      bool
	Profile       string
	GraphBackend  string

	cmd             *exec.Cmd
	stdin           io.WriteCloser
	waitDone        <-chan error
	shutdownTimeout time.Duration

	closeOnce sync.Once
	closeErr  error
}

type readLineResult struct {
	line []byte
	err  error
}

// StartSession resolves a core binary supporting local-host/v1, launches
// `<core-bin> local-host session --protocol local-host/v1 --profile <profile> <workspace-root>`,
// validates the single-line redacted discovery record from stdout, and returns
// a Session whose Close stops and reaps the child process.
func StartSession(ctx context.Context, opts StartOptions) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	workspaceRoot := strings.TrimSpace(opts.WorkspaceRoot)
	if workspaceRoot == "" {
		return nil, errors.New("local-host session requires a non-empty workspace root")
	}
	profile := strings.TrimSpace(opts.Profile)
	if profile == "" {
		profile = DefaultProfile
	}
	startupTimeout := opts.StartupTimeout
	if startupTimeout <= 0 {
		startupTimeout = defaultStartupTimeout
	}
	shutdownTimeout := opts.ShutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = defaultShutdownTimeout
	}

	coreBin, err := ResolveBinary(ctx, opts)
	if err != nil {
		return nil, err
	}

	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create local-host session stdin pipe: %w", err)
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		_ = stdinR.Close()
		_ = stdinW.Close()
		return nil, fmt.Errorf("create local-host session stdout pipe: %w", err)
	}

	cmd := exec.Command(coreBin, "local-host", "session", "--protocol", ProtocolV1, "--profile", profile, workspaceRoot) // #nosec G204 -- coreBin passed local-host/v1 handshake; args are fixed protocol flags plus validated workspace root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdin = stdinR
	cmd.Stdout = stdoutW
	cmd.Stderr = writerOrDiscard(opts.Stderr)

	if err := cmd.Start(); err != nil {
		_ = stdinR.Close()
		_ = stdinW.Close()
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		return nil, fmt.Errorf("start local-host session (%s): %w", coreBin, err)
	}
	_ = stdinR.Close()
	_ = stdoutW.Close()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	session := &Session{
		WorkspaceRoot:   workspaceRoot,
		CoreBinary:      coreBin,
		cmd:             cmd,
		stdin:           stdinW,
		waitDone:        waitDone,
		shutdownTimeout: shutdownTimeout,
	}

	line, err := readDiscoveryWithTimeout(ctx, stdoutR, startupTimeout)
	if err != nil {
		closeErr := session.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("%w (child status: %v)", err, closeErr)
		}
		return nil, err
	}

	rec, err := decodeSingleJSON[SessionDiscoveryRecord](line)
	if err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("decode local-host session discovery record: %w", err)
	}
	validated, err := ValidateDiscoveryRecord(rec)
	if err != nil {
		_ = session.Close()
		return nil, err
	}

	session.APIURL = validated.APIURL
	session.WorkspaceID = validated.WorkspaceID
	session.Attached = validated.Attached
	session.Profile = validated.Profile
	session.GraphBackend = validated.GraphBackend
	if strings.TrimSpace(validated.WorkspaceRoot) != "" {
		session.WorkspaceRoot = validated.WorkspaceRoot
	}
	return session, nil
}

// RunBootstrap delegates an eshu-bootstrap-index invocation to the core binary
// via `<core-bin> local-host bootstrap-index --protocol local-host/v1 <workspace-root> -- <args...>`.
// Its signature matches scan.Runtime.RunBootstrap; leading argv[0] is stripped
// when it names eshu-bootstrap-index.
func (s *Session) RunBootstrap(
	ctx context.Context,
	_ string,
	args []string,
	env []string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if s == nil || strings.TrimSpace(s.CoreBinary) == "" || strings.TrimSpace(s.WorkspaceRoot) == "" {
		return errors.New("local-host session is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	cmdArgs := []string{"local-host", "bootstrap-index", "--protocol", ProtocolV1, s.WorkspaceRoot}
	if forwarded := trimBootstrapArg0(args); len(forwarded) > 0 {
		cmdArgs = append(cmdArgs, "--")
		cmdArgs = append(cmdArgs, forwarded...)
	}

	cmd := exec.CommandContext(ctx, s.CoreBinary, cmdArgs...) // #nosec G204 -- CoreBinary passed local-host/v1 handshake; args are fixed protocol flags plus forwarded bootstrap CLI arguments
	if len(env) > 0 {
		cmd.Env = env
	}
	cmd.Stdout = writerOrDiscard(stdout)
	cmd.Stderr = writerOrDiscard(stderr)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("local-host bootstrap-index: %w", err)
	}
	return nil
}

// Close closes the session stdin pipe, signals SIGTERM if the child has not yet
// exited, falls back to SIGKILL after ShutdownTimeout, and waits for the child
// to be reaped. It is idempotent and safe on a nil receiver.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.closeErr = s.closeChild()
	})
	return s.closeErr
}

func (s *Session) closeChild() error {
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.cmd == nil || s.cmd.Process == nil || s.waitDone == nil {
		return nil
	}

	timeout := s.shutdownTimeout
	if timeout <= 0 {
		timeout = defaultShutdownTimeout
	}
	grace := min(250*time.Millisecond, timeout/4)
	if grace > 0 {
		graceTimer := time.NewTimer(grace)
		select {
		case waitErr := <-s.waitDone:
			graceTimer.Stop()
			return normalizeCloseExit(waitErr)
		case <-graceTimer.C:
		}
	}

	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		s.killProcessGroup()
		<-s.waitDone
		return fmt.Errorf("signal local-host session: %w", err)
	}

	remaining := timeout - grace
	if remaining <= 0 {
		remaining = time.Millisecond
	}
	killTimer := time.NewTimer(remaining)
	select {
	case waitErr := <-s.waitDone:
		killTimer.Stop()
		return normalizeCloseExit(waitErr)
	case <-killTimer.C:
		s.killProcessGroup()
		<-s.waitDone
		return fmt.Errorf("local-host session did not stop within %s; killed", timeout)
	}
}

func (s *Session) killProcessGroup() {
	if s.cmd == nil || s.cmd.Process == nil {
		return
	}
	if pid := s.cmd.Process.Pid; pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	_ = s.cmd.Process.Kill()
}

func readDiscoveryWithTimeout(ctx context.Context, stdoutR *os.File, timeout time.Duration) ([]byte, error) {
	startupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	lineCh := make(chan readLineResult, 1)
	go func() {
		line, err := readBoundedLine(stdoutR, maxDiscoveryLineBytes)
		lineCh <- readLineResult{line: line, err: err}
	}()

	select {
	case res := <-lineCh:
		_ = stdoutR.Close()
		return res.line, res.err
	case <-startupCtx.Done():
		_ = stdoutR.Close()
		<-lineCh
		return nil, fmt.Errorf("wait for local-host session discovery record: %w", startupCtx.Err())
	}
}

func readBoundedLine(r io.Reader, limit int) ([]byte, error) {
	reader := bufio.NewReaderSize(io.LimitReader(r, int64(limit+1)), 4096)
	line, err := reader.ReadBytes('\n')
	if len(line) > limit {
		return nil, fmt.Errorf("local-host session discovery record exceeds %d bytes", limit)
	}
	if err != nil {
		if errors.Is(err, io.EOF) {
			if len(bytes.TrimSpace(line)) == 0 {
				return nil, errors.New("local-host session exited before emitting discovery record")
			}
			return nil, errors.New("local-host session closed stdout before newline-terminated discovery record")
		}
		return nil, fmt.Errorf("read local-host session discovery record: %w", err)
	}
	return bytes.TrimSpace(line), nil
}

func trimBootstrapArg0(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	if filepath.Base(strings.TrimSpace(args[0])) == bootstrapBinaryName {
		return args[1:]
	}
	return args
}

func normalizeCloseExit(err error) error {
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() && ws.Signal() == syscall.SIGTERM {
			return nil
		}
	}
	return fmt.Errorf("local-host session exited: %w", err)
}

func writerOrDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}
