// Package shell implements the single `bash` tool for the no-harness runtime,
// with process-group isolation, model-controlled timeouts, live output streaming,
// and full-output disk spilling.
package shell

import (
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

// DefaultTimeout is the fallback command timeout when neither the model nor
// config specifies timeout_s.
const DefaultTimeout = 120 * time.Second

// ToolSpec returns the JSON-schema tool definition for the single `bash` tool,
// matching FreeHand's model-facing specification.
func ToolSpec(user string) map[string]any {
	if strings.TrimSpace(user) == "" {
		user = "user"
	}
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name": "bash",
			"description": fmt.Sprintf(
				"Run a bash command (bash -lc) as %s in the session workdir. Returns combined stdout+stderr and the "+
					"exit code; the process group is killed after timeout_s seconds. For a job that should keep running, "+
					"start it detached and log to a file: nohup CMD > LOG 2>&1 & then read LOG later.",
				user,
			),
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{
						"type": "string",
					},
					"timeout_s": map[string]any{
						"type":        "integer",
						"description": "seconds before the command is killed",
					},
					"description": map[string]any{
						"type": "string",
						"description": "Required: a clear, concise description of what this command does in active voice " +
							"and plain words (about 5-10 words for simple commands).",
					},
				},
				"required":             []string{"command", "description"},
				"additionalProperties": false,
			},
		},
	}
}

// Request configures one bash tool invocation.
type Request struct {
	Command     string
	Description string
	Workdir     string
	Timeout     time.Duration
	Env         []string
	OutputPath  string
	OnOutput    func(chunk string)
}

// Result captures the outcome of a bash tool execution.
type Result struct {
	Output    string
	ExitCode  int
	TimedOut  bool
	Cancelled bool
	Duration  time.Duration
}

// OK reports whether the command exited cleanly with status 0.
func (r Result) OK() bool {
	return r.ExitCode == 0 && !r.TimedOut && !r.Cancelled
}

// FormatToolOutput formats the command output and exit status for the model transcript.
func (r Result) FormatToolOutput(truncatedOutput string) string {
	var b strings.Builder
	b.WriteString(truncatedOutput)
	if truncatedOutput != "" && !strings.HasSuffix(truncatedOutput, "\n") {
		b.WriteByte('\n')
	}
	switch {
	case r.TimedOut:
		fmt.Fprintf(&b, "[timed out after %s; exit_code=%d]", r.Duration.Round(time.Millisecond), r.ExitCode)
	case r.Cancelled:
		fmt.Fprintf(&b, "[cancelled; exit_code=%d]", r.ExitCode)
	default:
		fmt.Fprintf(&b, "[exit_code=%d]", r.ExitCode)
	}
	return b.String()
}

// Executor runs bash commands in isolated process groups.
type Executor struct {
	defaultTimeout time.Duration
}

// NewExecutor creates a new Executor with the given fallback timeout.
func NewExecutor(defaultTimeout time.Duration) *Executor {
	if defaultTimeout <= 0 {
		defaultTimeout = DefaultTimeout
	}
	return &Executor{defaultTimeout: defaultTimeout}
}

// Run executes req.Command via `bash -lc` in its own process group.
// If ctx is cancelled or the timeout expires, the entire process group is killed.
func (e *Executor) Run(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Command) == "" {
		return Result{ExitCode: 2}, errors.New("bash command must not be empty")
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = e.defaultTimeout
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	//nolint:gosec // intentional shell execution for the no-harness bash tool
	cmd := exec.Command("bash", "-lc", req.Command)
	if req.Workdir != "" {
		cmd.Dir = req.Workdir
	}
	if len(req.Env) > 0 {
		cmd.Env = append(os.Environ(), req.Env...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	var outFile *os.File
	if req.OutputPath != "" {
		if err := os.MkdirAll(filepath.Dir(req.OutputPath), 0o700); err != nil {
			_ = pr.Close()
			_ = pw.Close()
			return Result{}, fmt.Errorf("create output dir: %w", err)
		}
		f, err := os.OpenFile(req.OutputPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			_ = pr.Close()
			_ = pw.Close()
			return Result{}, fmt.Errorf("open output file: %w", err)
		}
		outFile = f
		defer func() { _ = outFile.Close() }()
	}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return Result{}, fmt.Errorf("start bash: %w", err)
	}

	var (
		buf     bytes.Buffer
		readErr error
		readWG  sync.WaitGroup
	)
	readWG.Add(1)
	go func() {
		defer readWG.Done()
		chunk := make([]byte, 4096)
		for {
			n, err := pr.Read(chunk)
			if n > 0 {
				data := chunk[:n]
				_, _ = buf.Write(data)
				if outFile != nil {
					_, _ = outFile.Write(data)
				}
				if req.OnOutput != nil {
					req.OnOutput(string(data))
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					readErr = err
				}
				return
			}
		}
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	var (
		waitErr   error
		timedOut  bool
		cancelled bool
	)
	select {
	case waitErr = <-waitDone:
	case <-runCtx.Done():
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			timedOut = true
		} else {
			cancelled = true
		}
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		waitErr = <-waitDone
	}

	_ = pw.Close()
	readWG.Wait()
	_ = pr.Close()

	res := Result{
		Output:    buf.String(),
		TimedOut:  timedOut,
		Cancelled: cancelled,
		Duration:  time.Since(start),
	}

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
	}
	if readErr != nil {
		return res, fmt.Errorf("read bash output: %w", readErr)
	}
	return res, nil
}
