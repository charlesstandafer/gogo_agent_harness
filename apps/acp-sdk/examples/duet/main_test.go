package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestDuetInProcessRunner(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	if err := RunDuet(ctx, &buf, logger); err != nil {
		t.Fatalf("RunDuet failed: %v", err)
	}

	out := buf.String()

	expectedSubstrings := []string{
		"ACP v2 Duet In-Process Runner Completed Successfully!",
		"Total Conversation Turns: 3",
		"Turn 1: User > Hello from in-process duet runner!",
		"| Agent Thought: Analyzing input \"Hello from in-process duet runner!\" in-process...",
		"| Agent Chunk: Echoing: [Hello from in-process duet runner!] | ",
		"| Agent Chunk: duet turn completed successfully!",
		"| State: idle (stop_reason: end_turn)",
		"Turn 2: prompt=\"Tell me about ACP v2 streaming architecture.\"",
		"Turn 3: prompt=\"Goodbye and thank you!\"",
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(out, expected) {
			t.Errorf("expected duet output to contain %q, but got:\n%s", expected, out)
		}
	}
}
