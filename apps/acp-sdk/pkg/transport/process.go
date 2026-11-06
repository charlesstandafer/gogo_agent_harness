package transport

import (
	"context"
	"fmt"
	"io"
	"os/exec"
)

// ProcessOption configures the spawned child process.
type ProcessOption func(*exec.Cmd)

// WithEnv adds environment variables to the process.
func WithEnv(env []string) ProcessOption {
	return func(cmd *exec.Cmd) {
		cmd.Env = append(cmd.Environ(), env...)
	}
}

// WithDir sets the working directory for the process.
func WithDir(dir string) ProcessOption {
	return func(cmd *exec.Cmd) {
		cmd.Dir = dir
	}
}

// WithStderr sets the stderr writer for the process.
func WithStderr(w io.Writer) ProcessOption {
	return func(cmd *exec.Cmd) {
		cmd.Stderr = w
	}
}

// ProcessTransport wraps an agent subprocess speaking NDJSON over stdio.
type ProcessTransport struct {
	*NDJSONTransport
	cmd *exec.Cmd
}

// SpawnProcess launches an agent executable with stdin and stdout connected via NDJSONTransport.
func SpawnProcess(ctx context.Context, command string, args []string, opts ...ProcessOption) (*ProcessTransport, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	for _, opt := range opts {
		opt(cmd)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("start process: %w", err)
	}

	ndjson := NewNDJSONTransport(stdout, stdin)
	return &ProcessTransport{
		NDJSONTransport: ndjson,
		cmd:             cmd,
	}, nil
}

// Process returns the underlying exec.Cmd.
func (p *ProcessTransport) Process() *exec.Cmd {
	return p.cmd
}

// Close closes the stdio pipes and terminates the process.
func (p *ProcessTransport) Close() error {
	_ = p.NDJSONTransport.Close()
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	return p.cmd.Wait()
}
