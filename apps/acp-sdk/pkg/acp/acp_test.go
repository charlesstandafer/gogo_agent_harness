package acp_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

type mockAgent struct {
	acp.UnimplementedAgent
	conn       *acp.AgentSideConnection
	mu         sync.Mutex
	extMethods []string
	extNotifs  []string
}

var _ acp.Agent = (*mockAgent)(nil)
var _ acp.AgentConnector = (*mockAgent)(nil)

func (a *mockAgent) OnConnect(conn *acp.AgentSideConnection) {
	a.conn = conn
}

func (a *mockAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "mock-agent",
			Version: "1.0.0",
		},
	}, nil
}

func (a *mockAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return &schema.NewSessionResponse{
		SessionID: "sess-123",
	}, nil
}

func (a *mockAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	// Send an update chunk to client
	text := "Echo: Hello!"
	_ = a.conn.SessionUpdate(ctx, schema.SessionNotification{
		SessionID: req.SessionID,
		Update: schema.AnySessionUpdate{
			Update: schema.AgentMessageChunk{
				SessionUpdate: "agent_message_chunk",
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: text,
					},
				},
			},
		},
	})

	// Perform an elicitation on the client (reverse Agent -> Client RPC)
	elResp, err := a.conn.CreateElicitation(ctx, schema.CreateElicitationRequest{
		SessionID: req.SessionID,
		Message:   "Confirm access",
		Mode:      schema.ElicitationModeForm,
	})
	if err != nil {
		return nil, err
	}

	return &schema.PromptResponse{
		MessageID: "msg-123",
		FieldMeta: map[string]any{
			"confirmed": elResp.Content["confirmed"],
		},
	}, nil
}

func (a *mockAgent) ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error) {
	a.mu.Lock()
	a.extMethods = append(a.extMethods, method)
	a.mu.Unlock()
	return map[string]any{"status": "ok", "method": method}, nil
}

func (a *mockAgent) ExtNotification(ctx context.Context, method string, params json.RawMessage) error {
	a.mu.Lock()
	a.extNotifs = append(a.extNotifs, method)
	a.mu.Unlock()
	return nil
}

type mockClient struct {
	acp.UnimplementedClient
	receivedUpdates []schema.UpdateSessionNotification
}

var _ acp.Client = (*mockClient)(nil)

func (c *mockClient) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	c.receivedUpdates = append(c.receivedUpdates, notif)
	return nil
}

func (c *mockClient) CreateElicitation(ctx context.Context, req schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error) {
	resp := schema.NewAcceptElicitationResponse(map[string]any{
		"confirmed": true,
	})
	return &resp, nil
}

func TestAgentClientRoundTrip(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &mockAgent{}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 1. Initialize
	initResp, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "test-client",
			Version: "1.0.0",
		},
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}
	if initResp.Info.Name != "mock-agent" {
		t.Errorf("Unexpected agent info: %+v", initResp.Info)
	}

	// 2. NewSession
	sessResp, err := clientConn.NewSession(ctx, schema.NewSessionRequest{
		Cwd: "/workspace",
	})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}
	if sessResp.SessionID != "sess-123" {
		t.Errorf("Expected session ID sess-123, got %s", sessResp.SessionID)
	}

	// 3. Prompt (triggers session update and reverse file read)
	promptResp, err := clientConn.Prompt(ctx, schema.PromptRequest{
		SessionID: sessResp.SessionID,
		Prompt: []schema.AnyContentBlock{
			{
				Block: schema.TextContentBlock{
					Type: "text",
					Text: "Hello!",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}

	if promptResp.MessageID != "msg-123" {
		t.Errorf("Expected MessageID msg-123, got %s", promptResp.MessageID)
	}

	if promptResp.FieldMeta["confirmed"] != true {
		t.Errorf("Expected reverse confirmed true, got %v", promptResp.FieldMeta["confirmed"])
	}

	// 4. Verify SessionUpdate received
	for i := 0; i < 100; i++ {
		if len(client.receivedUpdates) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(client.receivedUpdates) != 1 {
		t.Fatalf("Expected 1 session update, got %d", len(client.receivedUpdates))
	}
	up := client.receivedUpdates[0]
	chunk, ok := up.Update.Update.(schema.AgentMessageChunk)
	if up.SessionID != "sess-123" || !ok {
		t.Errorf("Unexpected session update content: %+v", up)
	}
	if textBlock, ok := chunk.Content.Block.(schema.TextContentBlock); !ok || textBlock.Text != "Echo: Hello!" {
		t.Errorf("Unexpected chunk text: %+v", chunk.Content.Block)
	}
}

func TestRuntimeRejectCallsBeforeInitialize(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &mockAgent{}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	// Calling NewSession without Initialize should immediately return CodeInvalidRequest (-32600)
	_, err := clientConn.NewSession(ctx, schema.NewSessionRequest{Cwd: "/workspace"})
	if err == nil {
		t.Fatal("expected error calling NewSession before Initialize, got nil")
	}

	var reqErr *connection.RequestError
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidRequest {
		t.Fatalf("expected CodeInvalidRequest (-32600), got %v", err)
	}

	// Sending raw "session/new" across the wire to Agent router before "initialize" also returns -32600
	_, err = clientConn.Connection().SendRequest(ctx, acp.MethodSessionNew, schema.NewSessionRequest{Cwd: "/workspace"})
	if err == nil {
		t.Fatal("expected error sending raw session/new before initialize, got nil")
	}
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidRequest {
		t.Fatalf("expected CodeInvalidRequest (-32600) from Agent router, got %v", err)
	}
}

func TestRuntimeRejectMismatchedVersion(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &mockAgent{}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	// Initialize with mismatched protocol version (1 instead of 2)
	_, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: 1,
		Info: schema.Implementation{
			Name:    "legacy-client",
			Version: "1.0.0",
		},
	})
	if err == nil {
		t.Fatal("expected error on mismatched version, got nil")
	}

	var reqErr *connection.RequestError
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidParams {
		t.Fatalf("expected CodeInvalidParams (-32602), got %v", err)
	}
}

func TestUnimplementedAgentAndClientStubs(t *testing.T) {
	ctx := context.Background()
	var agent acp.Agent = acp.UnimplementedAgent{}
	var client acp.Client = acp.UnimplementedClient{}

	// Verify UnimplementedAgent request methods return ErrMethodNotFound
	agentReqChecks := []struct {
		name string
		fn   func() error
	}{
		{"Initialize", func() error { _, err := agent.Initialize(ctx, schema.InitializeRequest{}); return err }},
		{"Login", func() error { _, err := agent.Login(ctx, schema.LoginAuthRequest{}); return err }},
		{"Logout", func() error { _, err := agent.Logout(ctx, schema.LogoutAuthRequest{}); return err }},
		{"ListProviders", func() error { _, err := agent.ListProviders(ctx, schema.ListProvidersRequest{}); return err }},
		{"SetProvider", func() error { _, err := agent.SetProvider(ctx, schema.SetProviderRequest{}); return err }},
		{"DisableProvider", func() error { _, err := agent.DisableProvider(ctx, schema.DisableProviderRequest{}); return err }},
		{"NewSession", func() error { _, err := agent.NewSession(ctx, schema.NewSessionRequest{}); return err }},
		{"ListSessions", func() error { _, err := agent.ListSessions(ctx, schema.ListSessionsRequest{}); return err }},
		{"DeleteSession", func() error { _, err := agent.DeleteSession(ctx, schema.DeleteSessionRequest{}); return err }},
		{"ForkSession", func() error { _, err := agent.ForkSession(ctx, schema.ForkSessionRequest{}); return err }},
		{"ResumeSession", func() error { _, err := agent.ResumeSession(ctx, schema.ResumeSessionRequest{}); return err }},
		{"CloseSession", func() error { _, err := agent.CloseSession(ctx, schema.CloseSessionRequest{}); return err }},
		{"SetConfigOption", func() error {
			_, err := agent.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{})
			return err
		}},
		{"Prompt", func() error { _, err := agent.Prompt(ctx, schema.PromptRequest{}); return err }},
		{"McpMessage", func() error { _, err := agent.McpMessage(ctx, schema.MessageMcpRequest{}); return err }},
		{"StartNes", func() error { _, err := agent.StartNes(ctx, schema.StartNesRequest{}); return err }},
		{"SuggestNes", func() error { _, err := agent.SuggestNes(ctx, schema.SuggestNesRequest{}); return err }},
		{"CloseNes", func() error { _, err := agent.CloseNes(ctx, schema.CloseNesRequest{}); return err }},
		{"ExtMethod", func() error { _, err := agent.ExtMethod(ctx, "_custom/req", nil); return err }},
	}

	for _, tc := range agentReqChecks {
		if err := tc.fn(); !errors.Is(err, connection.ErrMethodNotFound) {
			t.Errorf("UnimplementedAgent.%s: expected ErrMethodNotFound, got %v", tc.name, err)
		}
	}

	// Verify UnimplementedAgent notification methods return nil
	agentNotifChecks := []struct {
		name string
		fn   func() error
	}{
		{"CancelSession", func() error { return agent.CancelSession(ctx, schema.CancelSessionNotification{}) }},
		{"NotifyMcp", func() error { return agent.NotifyMcp(ctx, schema.MessageMcpNotification{}) }},
		{"AcceptNes", func() error { return agent.AcceptNes(ctx, schema.AcceptNesNotification{}) }},
		{"RejectNes", func() error { return agent.RejectNes(ctx, schema.RejectNesNotification{}) }},
		{"DidOpen", func() error { return agent.DidOpen(ctx, schema.DidOpenDocumentNotification{}) }},
		{"DidChange", func() error { return agent.DidChange(ctx, schema.DidChangeDocumentNotification{}) }},
		{"DidClose", func() error { return agent.DidClose(ctx, schema.DidCloseDocumentNotification{}) }},
		{"DidSave", func() error { return agent.DidSave(ctx, schema.DidSaveDocumentNotification{}) }},
		{"DidFocus", func() error { return agent.DidFocus(ctx, schema.DidFocusDocumentNotification{}) }},
		{"ExtNotification", func() error { return agent.ExtNotification(ctx, "_custom/notif", nil) }},
	}

	for _, tc := range agentNotifChecks {
		if err := tc.fn(); err != nil {
			t.Errorf("UnimplementedAgent.%s: expected nil error, got %v", tc.name, err)
		}
	}

	// Verify UnimplementedClient request methods return ErrMethodNotFound
	clientReqChecks := []struct {
		name string
		fn   func() error
	}{
		{"RequestPermission", func() error {
			_, err := client.RequestPermission(ctx, schema.RequestPermissionRequest{})
			return err
		}},
		{"ConnectMcp", func() error { _, err := client.ConnectMcp(ctx, schema.ConnectMcpRequest{}); return err }},
		{"McpMessage", func() error { _, err := client.McpMessage(ctx, schema.MessageMcpRequest{}); return err }},
		{"DisconnectMcp", func() error { _, err := client.DisconnectMcp(ctx, schema.DisconnectMcpRequest{}); return err }},
		{"CreateElicitation", func() error {
			_, err := client.CreateElicitation(ctx, schema.CreateElicitationRequest{})
			return err
		}},
		{"ExtMethod", func() error { _, err := client.ExtMethod(ctx, "_custom/req", nil); return err }},
	}

	for _, tc := range clientReqChecks {
		if err := tc.fn(); !errors.Is(err, connection.ErrMethodNotFound) {
			t.Errorf("UnimplementedClient.%s: expected ErrMethodNotFound, got %v", tc.name, err)
		}
	}

	// Verify UnimplementedClient notification methods return nil
	clientNotifChecks := []struct {
		name string
		fn   func() error
	}{
		{"SessionUpdate", func() error { return client.SessionUpdate(ctx, schema.UpdateSessionNotification{}) }},
		{"NotifyMcp", func() error { return client.NotifyMcp(ctx, schema.MessageMcpNotification{}) }},
		{"CompleteElicitation", func() error {
			return client.CompleteElicitation(ctx, schema.CompleteElicitationNotification{})
		}},
		{"ExtNotification", func() error { return client.ExtNotification(ctx, "_custom/notif", nil) }},
	}

	for _, tc := range clientNotifChecks {
		if err := tc.fn(); err != nil {
			t.Errorf("UnimplementedClient.%s: expected nil error, got %v", tc.name, err)
		}
	}
}

func TestMethodRouterExtensionAndUnknownDispatch(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &mockAgent{}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Initialize first
	_, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "test-client",
			Version: "1.0.0",
		},
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	// 1. Extension call "_vendor/status" routes to ExtMethod
	rawResp, err := clientConn.ExtMethod(ctx, "_vendor/status", map[string]string{"ping": "pong"})
	if err != nil {
		t.Fatalf("expected _vendor/status to succeed via ExtMethod, got error: %v", err)
	}
	var extResp map[string]any
	if err := json.Unmarshal(rawResp, &extResp); err != nil {
		t.Fatalf("unmarshal ExtMethod response: %v", err)
	}
	if extResp["status"] != "ok" || extResp["method"] != "_vendor/status" {
		t.Errorf("unexpected ExtMethod response: %+v", extResp)
	}

	// 2. Non-extension call to ExtMethod returns CodeInvalidParams (-32602)
	_, err = clientConn.ExtMethod(ctx, "vendor/status", map[string]string{"ping": "pong"})
	if err == nil {
		t.Fatal("expected error for non-extension unknown method 'vendor/status', got nil")
	}
	var reqErr *connection.RequestError
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidParams {
		t.Fatalf("expected CodeInvalidParams (-32602) for 'vendor/status' via ExtMethod, got %v", err)
	}

	// 2b. Direct call across connection to unknown non-extension method returns CodeMethodNotFound (-32601)
	_, err = clientConn.Connection().SendRequest(ctx, "vendor/status", map[string]string{"ping": "pong"})
	if err == nil {
		t.Fatal("expected error for direct unknown method 'vendor/status', got nil")
	}
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeMethodNotFound {
		t.Fatalf("expected CodeMethodNotFound (-32601) for direct 'vendor/status', got %v", err)
	}

	// 3. Unimplemented standard method on agent returns -32601 (MethodNotFound)
	_, err = clientConn.Login(ctx, schema.LoginAuthRequest{MethodID: "oauth"})
	if err == nil {
		t.Fatal("expected error for unimplemented Login, got nil")
	}
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeMethodNotFound {
		t.Fatalf("expected CodeMethodNotFound (-32601) for unimplemented Login, got %v", err)
	}

	// 4. Notifications: non-extension unknown notification "vendor/event" sent across connection is ignored,
	// while "_vendor/event" routes to ExtNotification. Calling ExtNotification without "_" returns error.
	if err := clientConn.Connection().SendNotification(ctx, "vendor/event", map[string]any{"x": 1}); err != nil {
		t.Fatalf("SendNotification send failed: %v", err)
	}
	if err := clientConn.ExtNotification(ctx, "vendor/event", map[string]any{"x": 1}); err == nil {
		t.Fatal("expected error for non-extension method in ExtNotification, got nil")
	}
	if err := clientConn.ExtNotification(ctx, "_vendor/event", map[string]any{"x": 2}); err != nil {
		t.Fatalf("ExtNotification send failed: %v", err)
	}

	for i := 0; i < 100; i++ {
		agent.mu.Lock()
		n := len(agent.extNotifs)
		agent.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	agent.mu.Lock()
	defer agent.mu.Unlock()
	if len(agent.extNotifs) != 1 || agent.extNotifs[0] != "_vendor/event" {
		t.Errorf("expected only ['_vendor/event'] routed to ExtNotification, got %v", agent.extNotifs)
	}
}

type streamingMockAgent struct {
	acp.UnimplementedAgent
	conn            *acp.AgentSideConnection
	promptReturned  chan struct{}
	streamCompleted chan struct{}
}

func (a *streamingMockAgent) OnConnect(conn *acp.AgentSideConnection) {
	a.conn = conn
}

func (a *streamingMockAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: "streaming-agent", Version: "2.0.0"},
	}, nil
}

func (a *streamingMockAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return &schema.NewSessionResponse{SessionID: "sess-stream-1"}, nil
}

func (a *streamingMockAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	sessionID := req.SessionID

	// Stream updates asynchronously AFTER PromptResponse is returned to the client.
	go func() {
		defer close(a.streamCompleted)
		<-a.promptReturned

		bgCtx := context.Background()
		send := func(u schema.SessionUpdate) {
			_ = a.conn.SessionUpdate(bgCtx, schema.UpdateSessionNotification{
				SessionID: sessionID,
				Update:    schema.AnySessionUpdate{Update: u},
			})
		}

		send(schema.NewRunningStateUpdate())
		send(schema.AgentMessageChunk{
			SessionUpdate: "agent_message_chunk",
			MessageID:     "msg-agent-1",
			Content: schema.AnyContentBlock{
				Block: schema.TextContentBlock{Type: "text", Text: "Part 1 "},
			},
		})
		send(schema.SessionToolCallUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallID:    "tc-1",
			Title:         "Run linter",
			Status:        "completed",
		})
		send(schema.AgentMessageChunk{
			SessionUpdate: "agent_message_chunk",
			MessageID:     "msg-agent-1",
			Content: schema.AnyContentBlock{
				Block: schema.TextContentBlock{Type: "text", Text: "Part 2"},
			},
		})
		send(schema.NewIdleStateUpdate(schema.StopReasonEndTurn))
	}()

	return &schema.PromptResponse{MessageID: "msg-user-1"}, nil
}

func TestSessionUpdatesDeliveredIndependentlyFromPrompt(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &streamingMockAgent{
		promptReturned:  make(chan struct{}),
		streamCompleted: make(chan struct{}),
	}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if _, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: "test-client", Version: "2.0.0"},
	}); err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	sessResp, err := clientConn.NewSession(ctx, schema.NewSessionRequest{Cwd: "/workspace"})
	if err != nil {
		t.Fatalf("NewSession failed: %v", err)
	}

	updatesCh, unsubscribe := clientConn.SubscribeUpdates(sessResp.SessionID)
	defer unsubscribe()

	// Call Prompt: must return immediately before background streaming even starts!
	promptResp, err := clientConn.Prompt(ctx, schema.PromptRequest{
		SessionID: sessResp.SessionID,
		Prompt: []schema.AnyContentBlock{
			{Block: schema.TextContentBlock{Type: "text", Text: "Stream test"}},
		},
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}
	if promptResp.MessageID != "msg-user-1" {
		t.Fatalf("expected MessageID msg-user-1, got %s", promptResp.MessageID)
	}

	// Signal the agent's background goroutine that Prompt() has returned to the caller.
	close(agent.promptReturned)

	var streamed []schema.SessionUpdate
	for len(streamed) < 5 {
		select {
		case u, ok := <-updatesCh:
			if !ok {
				t.Fatal("updatesCh closed unexpectedly")
			}
			streamed = append(streamed, u)
		case <-ctx.Done():
			t.Fatalf("timed out waiting for streamed updates; received %d so far", len(streamed))
		}
	}

	<-agent.streamCompleted

	// Verify sequence: running -> chunk 1 -> tool_call_update -> chunk 2 -> idle (end_turn)
	st0, ok := streamed[0].(schema.StateUpdate)
	if !ok || st0.State != schema.SessionStateRunning {
		t.Errorf("update[0]: expected StateUpdate running, got %#v", streamed[0])
	}

	ch1, ok := streamed[1].(schema.AgentMessageChunk)
	if !ok {
		t.Errorf("update[1]: expected AgentMessageChunk, got %#v", streamed[1])
	} else if tb, ok := ch1.Content.Block.(schema.TextContentBlock); !ok || tb.Text != "Part 1 " {
		t.Errorf("update[1]: unexpected text block %#v", ch1.Content.Block)
	}

	tc2, ok := streamed[2].(schema.SessionToolCallUpdate)
	if !ok || tc2.ToolCallID != "tc-1" {
		t.Errorf("update[2]: expected SessionToolCallUpdate tc-1, got %#v", streamed[2])
	}

	ch3, ok := streamed[3].(schema.AgentMessageChunk)
	if !ok {
		t.Errorf("update[3]: expected AgentMessageChunk, got %#v", streamed[3])
	} else if tb, ok := ch3.Content.Block.(schema.TextContentBlock); !ok || tb.Text != "Part 2" {
		t.Errorf("update[3]: unexpected text block %#v", ch3.Content.Block)
	}

	st4, ok := streamed[4].(schema.StateUpdate)
	if !ok || st4.State != schema.SessionStateIdle || st4.StopReason == nil || *st4.StopReason != schema.StopReasonEndTurn {
		t.Errorf("update[4]: expected StateUpdate idle with end_turn, got %#v", streamed[4])
	}

	if len(client.receivedUpdates) != 5 {
		t.Errorf("expected client.SessionUpdate handler to also receive 5 updates, got %d", len(client.receivedUpdates))
	}
}

func TestNoticeAndCompactionUpdatesReachClient(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	defer agentTr.Close()
	defer clientTr.Close()

	agent := &mockAgent{}
	client := &mockClient{}

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	defer agentConn.Close()

	clientConn := acp.NewClientSideConnection(client, clientTr)
	defer clientConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if _, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: "test-client", Version: "2.0.0"},
	}); err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	updatesCh, unsubscribe := clientConn.SubscribeUpdates("sess-compaction")
	defer unsubscribe()

	_ = agentConn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-compaction",
		Update: schema.AnySessionUpdate{
			Update: schema.SessionNotice{
				SessionUpdate: "notice",
				Severity:      "info",
				Title:         "Context limit approaching",
			},
		},
	})
	_ = agentConn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-compaction",
		Update: schema.AnySessionUpdate{
			Update: schema.SessionCompactionUpdate{
				SessionUpdate: "compaction_update",
				CompactionID:  "cmp-1",
				Status:        "in_progress",
			},
		},
	})
	_ = agentConn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: "sess-compaction",
		Update: schema.AnySessionUpdate{
			Update: schema.SessionCompactionSummaryChunk{
				SessionUpdate: "compaction_summary_chunk",
				CompactionID:  "cmp-1",
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{Type: "text", Text: "Summary of turn 1"},
				},
			},
		},
	})

	var got []schema.SessionUpdate
	for len(got) < 3 {
		select {
		case u := <-updatesCh:
			got = append(got, u)
		case <-ctx.Done():
			t.Fatalf("timed out waiting for notice/compaction updates; got %d", len(got))
		}
	}

	if notice, ok := got[0].(schema.SessionNotice); !ok || notice.Title != "Context limit approaching" {
		t.Errorf("expected SessionNotice, got %#v", got[0])
	}
	if cmp, ok := got[1].(schema.SessionCompactionUpdate); !ok || cmp.CompactionID != "cmp-1" {
		t.Errorf("expected SessionCompactionUpdate, got %#v", got[1])
	}
	if chunk, ok := got[2].(schema.SessionCompactionSummaryChunk); !ok || chunk.CompactionID != "cmp-1" {
		t.Errorf("expected SessionCompactionSummaryChunk, got %#v", got[2])
	}
}

type emptyMethodAgent struct {
	acp.UnimplementedAgent
}

func (e *emptyMethodAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "empty-agent",
			Version: "1.0.0",
		},
	}, nil
}

func (e *emptyMethodAgent) CloseSession(ctx context.Context, req schema.CloseSessionRequest) (*schema.CloseSessionResponse, error) {
	return nil, nil // Handler returns nil, nil
}

func (e *emptyMethodAgent) Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error) {
	return nil, nil // Handler returns nil, nil
}

func TestEmptyResponseWireFormat(t *testing.T) {
	t1, t2 := transport.NewMemoryTransportPair(50)
	defer func() {
		_ = t1.Close()
		_ = t2.Close()
	}()

	agent := &emptyMethodAgent{}
	client := &mockClient{}

	initStateAgent := acp.NewInitializationState()
	agentRouter := acp.NewAgentRouter(agent, initStateAgent)
	agentConn := connection.NewConnection(t2, agentRouter.DispatchMethod, agentRouter.DispatchNotification)
	defer func() { _ = agentConn.Close() }()

	initStateClient := acp.NewInitializationState()
	clientRouter := acp.NewClientRouter(client, initStateClient)
	clientConn := connection.NewConnection(t1, clientRouter.DispatchMethod, clientRouter.DispatchNotification)
	defer func() { _ = clientConn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Initialize
	initReq := schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "test-client",
			Version: "1.0.0",
		},
	}
	rawResp, err := clientConn.SendRequest(ctx, acp.MethodInitialize, initReq)
	if err != nil {
		t.Fatalf("initialize failed: %v", err)
	}
	var initResp schema.InitializeResponse
	if err := json.Unmarshal(rawResp, &initResp); err != nil {
		t.Fatalf("unmarshal initResp: %v", err)
	}
	_ = initStateClient.Complete(initResp)

	// Call CloseSession which returns nil, nil from agent
	rawClose, err := clientConn.SendRequest(ctx, acp.MethodSessionClose, schema.CloseSessionRequest{SessionID: "s1"})
	if err != nil {
		t.Fatalf("CloseSession failed: %v", err)
	}
	if string(rawClose) != "{}" {
		t.Fatalf("expected wire response for session/close to be '{}', got %s", string(rawClose))
	}

	// Call Login which returns nil, nil from agent
	rawLogin, err := clientConn.SendRequest(ctx, acp.MethodAuthLogin, schema.LoginAuthRequest{MethodID: "token"})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if string(rawLogin) != "{}" {
		t.Fatalf("expected wire response for auth/login to be '{}', got %s", string(rawLogin))
	}
}
