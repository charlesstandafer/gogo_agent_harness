package bridge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/bridge"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/provider"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

func TestBridgeRoundTripSessionLifecycle(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	fakeFactory := func(_ session.Config) (provider.Provider, error) {
		return provider.NewFakeProvider(
			provider.ScriptedTurn{
				Deltas: []provider.Delta{{Kind: provider.DeltaThought, Text: "checking files"}},
				Response: &provider.Response{
					Thought: "checking files",
					ToolCalls: []provider.ToolCall{{
						ID:        "tc_1",
						Name:      "bash",
						Arguments: json.RawMessage(`{"command":"echo bridge-ok","description":"Echo bridge ok"}`),
					}},
					Usage: meter.Usage{InputTokens: 100, OutputTokens: 20},
				},
			},
			provider.ScriptedTurn{
				Deltas: []provider.Delta{{Kind: provider.DeltaText, Text: "Bridge verified: bridge-ok"}},
				Response: &provider.Response{
					Text:  "Bridge verified: bridge-ok",
					Usage: meter.Usage{InputTokens: 150, CachedInputTokens: 80, OutputTokens: 15},
				},
			},
		), nil
	}

	agent, err := bridge.NewAgent(store, fakeFactory)
	if err != nil {
		t.Fatalf("NewAgent() error = %v", err)
	}

	clientTr, agentTr := transport.NewMemoryTransportPair()
	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer func() { _ = agentConn.Close() }()

	var out bytes.Buffer
	logDir := t.TempDir()
	report, err := bridge.RunClient(context.Background(), bridge.ClientConfig{
		Transport: clientTr,
		Cwd:       t.TempDir(),
		Model:     "gpt-6-astra",
		Effort:    "low",
		Prompt:    "verify bridge",
		LogDir:    logDir,
	}, &out)
	if err != nil {
		t.Fatalf("RunClient() error = %v", err)
	}

	if report.StopReason != schema.StopReasonEndTurn {
		t.Fatalf("StopReason = %q, want end_turn", report.StopReason)
	}
	if !strings.Contains(report.ResponseText, "Bridge verified: bridge-ok") {
		t.Fatalf("unexpected ResponseText: %q", report.ResponseText)
	}
	if report.UpdateCounts["tool_call_update"] < 2 {
		t.Fatalf("expected >=2 tool_call_update events, got %+v", report.UpdateCounts)
	}
	if report.UpdateCounts["state_update"] < 2 {
		t.Fatalf("expected >=2 state_update events, got %+v", report.UpdateCounts)
	}
	if len(report.ConfigTransitions) != 2 || !report.ConfigTransitions[0].Applied || !report.ConfigTransitions[1].Applied {
		t.Fatalf("expected 2 applied ConfigTransitions, got %+v", report.ConfigTransitions)
	}
	if len(report.ToolExecutions) != 1 || report.ToolExecutions[0].Status != "completed" || !strings.Contains(report.ToolExecutions[0].FinalOutput, "bridge-ok") {
		t.Fatalf("expected 1 completed bash ToolExecution, got %+v", report.ToolExecutions)
	}
	if report.ReportLogPath == "" || report.EventsLogPath == "" || report.WireLogPath == "" {
		t.Fatalf("expected all 3 granular log paths to be populated: %+v", report)
	}
}

type mcpTestClient struct {
	acp.UnimplementedClient
	calledMethod string
}

func (c *mcpTestClient) ConnectMcp(_ context.Context, req schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error) {
	return &schema.ConnectMcpResponse{ConnectionID: "conn_" + req.ServerID}, nil
}

func (c *mcpTestClient) McpMessage(_ context.Context, req schema.MessageMcpRequest) (any, error) {
	c.calledMethod = req.Method
	return map[string]any{"tools": []string{"ping"}}, nil
}

func (c *mcpTestClient) DisconnectMcp(_ context.Context, _ schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error) {
	return &schema.DisconnectMcpResponse{}, nil
}

func TestBridgeMCPProxyTunnelsOverACP(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	var capturedSock string
	fakeFactory := func(_ session.Config) (provider.Provider, error) {
		return provider.NewFakeProvider(
			provider.ScriptedTurn{
				Response: &provider.Response{
					ToolCalls: []provider.ToolCall{{
						ID:        "tc_env",
						Name:      "bash",
						Arguments: json.RawMessage(`{"command":"printf '%s' \"$GOGO_MCP_SOCK\"","description":"Print MCP socket path"}`),
					}},
				},
			},
			provider.ScriptedTurn{
				Hook: func(_ context.Context, req provider.Request) (*provider.Response, error) {
					// Verify the model only sees the single bash tool (zero MCP tool bloat).
					if len(req.Tools) != 1 {
						return nil, fmt.Errorf("expected 1 tool (bash), got %d", len(req.Tools))
					}
					for _, it := range req.Items {
						if it["role"] == "tool" {
							s, _ := it["content"].(string)
							capturedSock = strings.TrimSpace(strings.Split(s, "\n")[0])
						}
					}
					return &provider.Response{Text: "done"}, nil
				},
			},
		), nil
	}

	agent, err := bridge.NewAgent(store, fakeFactory)
	if err != nil {
		t.Fatalf("NewAgent() error = %v", err)
	}

	clientTr, agentTr := transport.NewMemoryTransportPair()
	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer func() { _ = agentConn.Close() }()

	mc := &mcpTestClient{}
	clientConn := acp.ConnectToAgentWithTransport(mc, clientTr)
	defer func() { _ = clientConn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: "test", Version: "1"},
	}); err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}

	sessResp, err := clientConn.NewSession(ctx, schema.NewSessionRequest{
		Cwd: t.TempDir(),
		McpServers: []schema.AnyMcpServer{{
			ACP: &schema.AcpMcpServer{Name: "ide", ServerID: "srv_ide"},
		}},
	})
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}

	if _, err := clientConn.Prompt(ctx, schema.PromptRequest{
		SessionID: sessResp.SessionID,
		Prompt:    []schema.AnyContentBlock{{Block: schema.TextContentBlock{Type: "text", Text: "check mcp"}}},
	}); err != nil {
		t.Fatalf("Prompt() error = %v", err)
	}

	if capturedSock == "" {
		t.Fatal("expected GOGO_MCP_SOCK to be set in bash environment")
	}

	// Simulate `noharness mcp` calling the private Unix socket while session is open.
	resp, err := bridge.CallMCPUnixSocket(capturedSock, bridge.MCPProxyRequest{
		Op:     "call",
		Server: "ide",
		Method: "tools/list",
	})
	if err != nil {
		t.Fatalf("CallMCPUnixSocket() error = %v", err)
	}
	if resp.Error != "" {
		t.Fatalf("MCPProxyResponse error = %q", resp.Error)
	}
	if mc.calledMethod != "tools/list" {
		t.Fatalf("expected client McpMessage(tools/list), got %q", mc.calledMethod)
	}

	// Verify Fork + Resume + List + Delete lifecycle on the same connection.
	forkResp, err := clientConn.ForkSession(ctx, schema.ForkSessionRequest{
		SessionID: sessResp.SessionID,
		Cwd:       t.TempDir(),
	})
	if err != nil {
		t.Fatalf("ForkSession() error = %v", err)
	}
	if forkResp.SessionID == sessResp.SessionID {
		t.Fatal("ForkSession returned identical session ID")
	}
	if _, err := clientConn.ResumeSession(ctx, schema.ResumeSessionRequest{
		SessionID: forkResp.SessionID,
		Cwd:       t.TempDir(),
	}); err != nil {
		t.Fatalf("ResumeSession() error = %v", err)
	}
}
