package acp_test

import (
	"context"
	"testing"
	"time"

	"github.com/agentclientprotocol/go-sdk/pkg/acp"
	"github.com/agentclientprotocol/go-sdk/pkg/schema"
	"github.com/agentclientprotocol/go-sdk/pkg/transport"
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
		AgentInfo: &schema.Implementation{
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
		Update: schema.SessionUpdate{
			AgentMessageChunk: &schema.AgentMessageChunk{
				Content: schema.TextContentBlock{
					Type: "text",
					Text: text,
				},
			},
		},
	})

	// Perform a file read on the client
	readResp, err := a.conn.ReadTextFile(ctx, schema.ReadTextFileRequest{
		SessionID: req.SessionID,
		Path:      "/workspace/foo.txt",
	})
	if err != nil {
		return nil, err
	}

	return &schema.PromptResponse{
		StopReason: schema.StopReasonEndTurn,
		Meta: map[string]any{
			"readContent": readResp.Content,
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

func (c *mockClient) ReadTextFile(ctx context.Context, req schema.ReadTextFileRequest) (*schema.ReadTextFileResponse, error) {
	return &schema.ReadTextFileResponse{
		Content: "file contents of " + req.Path,
	}, nil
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
	})
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}
	if initResp.AgentInfo == nil || initResp.AgentInfo.Name != "mock-agent" {
		t.Errorf("Unexpected agent info: %+v", initResp.AgentInfo)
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
		Prompt: []schema.ContentBlock{
			{
				Text: &schema.TextContentBlock{
					Type: "text",
					Text: "Hello!",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}

	if promptResp.StopReason != schema.StopReasonEndTurn {
		t.Errorf("Expected StopReasonEndTurn, got %s", promptResp.StopReason)
	}

	if promptResp.Meta["readContent"] != "file contents of /workspace/foo.txt" {
		t.Errorf("Expected reverse readContent, got %v", promptResp.Meta["readContent"])
	}

	// 4. Verify SessionUpdate received and processed before prompt returned
	if len(client.receivedUpdates) != 1 {
		t.Fatalf("Expected 1 session update, got %d", len(client.receivedUpdates))
	}
	up := client.receivedUpdates[0]
	if up.SessionID != "sess-123" || up.Update.AgentMessageChunk == nil {
		t.Errorf("Unexpected session update content: %+v", up)
	}
}
