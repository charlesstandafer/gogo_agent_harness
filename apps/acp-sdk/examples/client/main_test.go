package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestExampleClientUpdates(t *testing.T) {
	var buf bytes.Buffer
	client := NewExampleClient(&buf)

	ctx := context.Background()

	// 1. Agent message chunk
	err := client.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-1",
		Update: schema.AnySessionUpdate{
			Update: schema.AgentMessageChunk{
				SessionUpdate: "agent_message_chunk",
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: "hello from agent",
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("SessionUpdate failed: %v", err)
	}

	// 2. Tool call start
	err = client.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-1",
		Update: schema.AnySessionUpdate{
			Update: schema.ToolCallStart{
				SessionUpdate: "tool_call",
				ToolCallID:    "tc-1",
				Title:         "fetch_docs",
			},
		},
	})
	if err != nil {
		t.Fatalf("SessionUpdate tool start failed: %v", err)
	}

	// 3. Tool call progress
	err = client.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-1",
		Update: schema.AnySessionUpdate{
			Update: schema.ToolCallProgress{
				SessionUpdate: "tool_call_update",
				ToolCallID:    "tc-1",
				Title:         "fetch_docs",
				Status:        "completed",
			},
		},
	})
	if err != nil {
		t.Fatalf("SessionUpdate tool progress failed: %v", err)
	}

	// 4. Elicitation create & complete
	elResp, err := client.CreateElicitation(ctx, schema.CreateElicitationRequest{
		Message:   "Confirm action?",
		Mode:      schema.ElicitationModeForm,
		SessionID: "sess-1",
	})
	if err != nil {
		t.Fatalf("CreateElicitation failed: %v", err)
	}
	if elResp.Action != schema.ElicitationActionDecline {
		t.Errorf("expected elicitation action %q, got %q", schema.ElicitationActionDecline, elResp.Action)
	}

	err = client.CompleteElicitation(ctx, schema.CompleteElicitationNotification{
		ElicitationID: "el-123",
	})
	if err != nil {
		t.Fatalf("CompleteElicitation failed: %v", err)
	}

	out := buf.String()
	expectedLines := []string{
		"| Agent: hello from agent",
		"| Tool Call [tc-1]: fetch_docs",
		"| Tool Call [tc-1] fetch_docs: status=completed",
		"| Agent requested input: Confirm action? (form)",
		"| Agent completed elicitation: el-123",
	}

	for _, expected := range expectedLines {
		if !strings.Contains(out, expected) {
			t.Errorf("expected output to contain %q, but got:\n%s", expected, out)
		}
	}
}

func TestResolveAgentCommand(t *testing.T) {
	// 1. Regular binary
	prog, args, _ := resolveAgentCommand("my-agent", []string{"--port", "8080"})
	if prog != "my-agent" {
		t.Errorf("expected prog 'my-agent', got %q", prog)
	}
	if len(args) != 2 || args[0] != "--port" || args[1] != "8080" {
		t.Errorf("unexpected args: %v", args)
	}

	// 2. Python script
	tmpDir := t.TempDir()
	pyFile := filepath.Join(tmpDir, "test_agent.py")
	if err := os.WriteFile(pyFile, []byte("#!/usr/bin/env python3\n"), 0644); err != nil {
		t.Fatal(err)
	}

	pyProg, pyArgs, _ := resolveAgentCommand(pyFile, []string{"--debug"})
	if !strings.Contains(pyProg, "python") {
		t.Errorf("expected python binary, got %q", pyProg)
	}
	if len(pyArgs) == 0 || pyArgs[0] != pyFile || pyArgs[1] != "--debug" {
		t.Errorf("unexpected pyArgs: %v", pyArgs)
	}
}

func TestRunClientWithGoEchoAgent(t *testing.T) {
	// Build echo-agent binary in a temporary directory
	tmpDir := t.TempDir()
	echoAgentBin := filepath.Join(tmpDir, "echo-agent")

	buildCmd := exec.Command("go", "build", "-o", echoAgentBin, "../echo-agent")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build echo-agent: %v\nOutput: %s", err, string(out))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	input := strings.NewReader("Hello Echo\nSecond Line\n")
	var output bytes.Buffer

	err := RunClient(ctx, echoAgentBin, nil, input, &output)
	if err != nil {
		t.Fatalf("RunClient failed with echo-agent: %v", err)
	}

	outStr := output.String()
	if !strings.Contains(outStr, "| Agent: Hello Echo") {
		t.Errorf("expected output to contain '| Agent: Hello Echo', got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "| Agent: Second Line") {
		t.Errorf("expected output to contain '| Agent: Second Line', got:\n%s", outStr)
	}
}

func TestRunClientWithPythonEchoAgent(t *testing.T) {
	pythonPath, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available, skipping cross-language test")
	}

	// Find python-sdk/examples/echo_agent.py
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	// Navigate to repo root from apps/acp-sdk/examples/client
	dir := cwd
	var echoAgentPy string
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "python-sdk", "examples", "echo_agent.py")
		if _, err := os.Stat(candidate); err == nil {
			echoAgentPy = candidate
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if echoAgentPy == "" {
		t.Skip("python echo agent not found")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	input := strings.NewReader("Hello from Go to Python\n")
	var output bytes.Buffer

	err = RunClient(ctx, echoAgentPy, nil, input, &output)
	if err != nil {
		t.Fatalf("RunClient failed with python echo_agent.py: %v", err)
	}

	outStr := output.String()
	if !strings.Contains(outStr, "| Agent: Hello from Go to Python") {
		t.Errorf("expected output to contain '| Agent: Hello from Go to Python', got:\n%s", outStr)
	}
	_ = pythonPath
}
