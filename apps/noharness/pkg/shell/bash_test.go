package shell_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/shell"
)

func TestExecutorRun(t *testing.T) {
	t.Parallel()

	exec := shell.NewExecutor(5 * time.Second)
	outPath := filepath.Join(t.TempDir(), "0001.txt")

	var streamed strings.Builder
	res, err := exec.Run(context.Background(), shell.Request{
		Command:     "echo hello-stdout && echo hello-stderr >&2",
		Description: "Print to stdout and stderr",
		OutputPath:  outPath,
		OnOutput: func(chunk string) {
			streamed.WriteString(chunk)
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !res.OK() || res.ExitCode != 0 {
		t.Fatalf("expected OK result, got %+v", res)
	}
	if !strings.Contains(res.Output, "hello-stdout") || !strings.Contains(res.Output, "hello-stderr") {
		t.Fatalf("unexpected output: %q", res.Output)
	}
	if streamed.String() != res.Output {
		t.Fatalf("streamed output %q != full output %q", streamed.String(), res.Output)
	}
	disk, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if string(disk) != res.Output {
		t.Fatalf("disk output %q != full output %q", string(disk), res.Output)
	}
}

func TestExecutorTimeoutKillsProcessGroup(t *testing.T) {
	t.Parallel()

	exec := shell.NewExecutor(5 * time.Second)
	start := time.Now()
	res, err := exec.Run(context.Background(), shell.Request{
		Command:     "sleep 30 & sleep 30",
		Description: "Sleep until killed by timeout",
		Timeout:     250 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !res.TimedOut {
		t.Fatalf("expected TimedOut=true, got %+v", res)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("process group kill took too long: %s", elapsed)
	}
}

func TestExecutorCancelKillsProcessGroup(t *testing.T) {
	t.Parallel()

	exec := shell.NewExecutor(5 * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()

	res, err := exec.Run(ctx, shell.Request{
		Command:     "sleep 30",
		Description: "Sleep until cancelled",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !res.Cancelled {
		t.Fatalf("expected Cancelled=true, got %+v", res)
	}
}
