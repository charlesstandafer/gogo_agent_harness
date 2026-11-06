package acp_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

type interopTestClient struct {
	acp.UnimplementedClient
	mu      sync.Mutex
	updates []schema.SessionUpdate
}

func (c *interopTestClient) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updates = append(c.updates, notif.Update.Update)
	return nil
}

func (c *interopTestClient) getUpdates() []schema.SessionUpdate {
	c.mu.Lock()
	defer c.mu.Unlock()
	copied := make([]schema.SessionUpdate, len(c.updates))
	copy(copied, c.updates)
	return copied
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := cwd
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "python-sdk", "examples", "echo_agent.py")
		if _, err := os.Stat(candidate); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skip("repository root containing python-sdk not found")
	return ""
}

func findPythonBinary(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python3", "python"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("python3 not found in PATH")
	return ""
}

func TestCrossLanguageInterop_PythonEchoAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-language interop test in short mode")
	}

	repoRoot := findRepoRoot(t)
	pythonBin := findPythonBinary(t)

	echoAgentScript := filepath.Join(repoRoot, "python-sdk", "examples", "echo_agent.py")
	pythonSrcDir := filepath.Join(repoRoot, "python-sdk", "src")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 1. Go Client spawns Python echo_agent.py via transport.SpawnProcess
	procTransport, err := transport.SpawnProcess(
		ctx,
		pythonBin,
		[]string{echoAgentScript},
		transport.WithEnv([]string{"PYTHONPATH=" + pythonSrcDir}),
		transport.WithStderr(os.Stderr),
	)
	if err != nil {
		t.Fatalf("SpawnProcess failed: %v", err)
	}
	t.Cleanup(func() {
		_ = procTransport.Close()
	})

	client := &interopTestClient{}
	conn := acp.ConnectToAgentWithTransport(client, procTransport)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	// 2. Handshake: Initialize request
	initResp, err := conn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "go-interop-test-client",
			Title:   "Go ACP v2 Interop Client",
			Version: acp.Version,
		},
		Capabilities: &schema.ClientCapabilities{},
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	if initResp.ProtocolVersion != acp.ProtocolVersion {
		t.Errorf("InitializeResponse.ProtocolVersion = %d, want %d", initResp.ProtocolVersion, acp.ProtocolVersion)
	}

	// 3. Session creation: session/new
	sessionResp, err := conn.NewSession(ctx, schema.NewSessionRequest{
		Cwd:        "/workspace",
		McpServers: []schema.AnyMcpServer{},
	})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}

	if sessionResp.SessionID == "" {
		t.Fatalf("NewSession returned empty sessionId")
	}

	// 4. Prompt submission & subscription to updates
	updatesCh, cancelSub := conn.SubscribeUpdates(sessionResp.SessionID)
	defer cancelSub()

	turns := []string{
		"Hello from Go ACP v2 cross-language test harness!",
		"Second multi-turn prompt over stdio transport.",
	}

	for turnIndex, promptText := range turns {
		promptReq := schema.PromptRequest{
			SessionID: sessionResp.SessionID,
			Prompt: []schema.AnyContentBlock{
				{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: promptText,
					},
				},
			},
		}

		_, err := conn.Prompt(ctx, promptReq)
		if err != nil {
			t.Fatalf("turn %d: Prompt failed: %v", turnIndex+1, err)
		}

		foundEcho := false
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()

	receiveLoop:
		for {
			select {
			case <-ctx.Done():
				t.Fatalf("turn %d: context timeout waiting for update: %v", turnIndex+1, ctx.Err())
			case <-timer.C:
				t.Fatalf("turn %d: timed out waiting for agent_message_chunk with echo %q", turnIndex+1, promptText)
			case update, ok := <-updatesCh:
				if !ok {
					t.Fatalf("turn %d: update channel closed unexpectedly", turnIndex+1)
				}
				if chunk, ok := update.(schema.AgentMessageChunk); ok {
					if tb, ok := chunk.Content.Block.(schema.TextContentBlock); ok {
						if tb.Text == promptText {
							foundEcho = true
							break receiveLoop
						}
					}
				}
			}
		}

		if !foundEcho {
			t.Errorf("turn %d: expected echo %q not received", turnIndex+1, promptText)
		}
	}
}

func TestCrossLanguageInterop_GoEchoAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}

	repoRoot := findRepoRoot(t)
	echoAgentPkg := filepath.Join(repoRoot, "apps", "acp-sdk", "examples", "echo-agent")

	tmpDir := t.TempDir()
	echoAgentBin := filepath.Join(tmpDir, "go-echo-agent")

	buildCmd := exec.Command("go", "build", "-o", echoAgentBin, echoAgentPkg)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build go-echo-agent: %v\nOutput: %s", err, string(out))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	procTransport, err := transport.SpawnProcess(ctx, echoAgentBin, nil, transport.WithStderr(os.Stderr))
	if err != nil {
		t.Fatalf("SpawnProcess failed: %v", err)
	}
	t.Cleanup(func() {
		_ = procTransport.Close()
	})

	client := &interopTestClient{}
	conn := acp.ConnectToAgentWithTransport(client, procTransport)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	initResp, err := conn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "go-interop-test-client",
			Title:   "Go ACP v2 Interop Client",
			Version: acp.Version,
		},
		Capabilities: &schema.ClientCapabilities{},
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	if initResp.ProtocolVersion != acp.ProtocolVersion {
		t.Errorf("InitializeResponse.ProtocolVersion = %d, want %d", initResp.ProtocolVersion, acp.ProtocolVersion)
	}

	sessionResp, err := conn.NewSession(ctx, schema.NewSessionRequest{
		Cwd:        "/workspace",
		McpServers: []schema.AnyMcpServer{},
	})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}

	updatesCh, cancelSub := conn.SubscribeUpdates(sessionResp.SessionID)
	defer cancelSub()

	promptText := "Testing Go agent stdio interop"
	_, err = conn.Prompt(ctx, schema.PromptRequest{
		SessionID: sessionResp.SessionID,
		Prompt: []schema.AnyContentBlock{
			{
				Block: schema.TextContentBlock{
					Type: "text",
					Text: promptText,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}

	foundEcho := false
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

receiveLoop:
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("context error waiting for echo: %v", ctx.Err())
		case <-timer.C:
			t.Fatalf("timed out waiting for echo %q", promptText)
		case update, ok := <-updatesCh:
			if !ok {
				t.Fatalf("update channel closed prematurely")
			}
			if chunk, ok := update.(schema.AgentMessageChunk); ok {
				if tb, ok := chunk.Content.Block.(schema.TextContentBlock); ok && tb.Text == promptText {
					foundEcho = true
				}
			}
			if state, ok := update.(schema.StateUpdate); ok && state.State == schema.SessionStateIdle {
				break receiveLoop
			}
		}
	}

	if !foundEcho {
		t.Errorf("expected echo %q was not received", promptText)
	}
}
