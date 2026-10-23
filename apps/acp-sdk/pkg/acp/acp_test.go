package acp_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

type mockAgent struct {
	acp.UnimplementedAgent
	conn *acp.AgentSideConnection
}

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

type mockClient struct {
	acp.UnimplementedClient
	receivedUpdates []schema.SessionNotification
}

func (c *mockClient) SessionUpdate(ctx context.Context, notif schema.SessionNotification) error {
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
