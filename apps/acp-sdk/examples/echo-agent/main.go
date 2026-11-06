package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

// EchoAgent is a reference ACP v2 agent that echoes user prompt text blocks back
// over session/update notifications.
type EchoAgent struct {
	acp.UnimplementedAgent
	mu   sync.RWMutex
	conn *acp.AgentSideConnection
}

var (
	_ acp.Agent          = (*EchoAgent)(nil)
	_ acp.AgentConnector = (*EchoAgent)(nil)
)

// OnConnect stores the active AgentSideConnection when connected to a transport.
func (a *EchoAgent) OnConnect(conn *acp.AgentSideConnection) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conn = conn
}

func (a *EchoAgent) connection() *acp.AgentSideConnection {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn
}

// Initialize negotiates ACP v2 protocol version and capabilities with the client.
func (a *EchoAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "go-echo-agent",
			Title:   "Go ACP v2 Echo Agent",
			Version: acp.Version,
		},
		Capabilities: &schema.AgentCapabilities{
			Session: &schema.SessionCapabilities{
				Prompt: &schema.PromptCapabilities{},
			},
		},
	}, nil
}

// NewSession creates a new session with a unique UUID.
func (a *EchoAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return &schema.NewSessionResponse{
		SessionID: "sess-" + newUUID(),
	}, nil
}

// Prompt accepts a user prompt, emits running state, echoes the user message and
// each text block as agent_message_chunk updates, transitions back to idle with
// stopReason "end_turn", and returns the prompt's messageId.
func (a *EchoAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	userMessageID := "msg-" + newUUID()
	agentMessageID := "msg-" + newUUID()

	conn := a.connection()
	if conn != nil {
		sendUpdate := func(u schema.SessionUpdate) error {
			return conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
				SessionID: req.SessionID,
				Update:    schema.AnySessionUpdate{Update: u},
			})
		}

		if err := sendUpdate(schema.NewRunningStateUpdate()); err != nil {
			return nil, err
		}

		if err := sendUpdate(schema.UserMessageUpdate{
			SessionUpdate: "user_message",
			MessageID:     userMessageID,
			Content:       req.Prompt,
		}); err != nil {
			return nil, err
		}

		for _, block := range req.Prompt {
			tb, ok := block.Block.(schema.TextContentBlock)
			if !ok {
				continue
			}
			if err := sendUpdate(schema.AgentMessageChunk{
				SessionUpdate: "agent_message_chunk",
				MessageID:     agentMessageID,
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: tb.Text,
					},
				},
			}); err != nil {
				return nil, err
			}
		}

		if err := sendUpdate(schema.NewIdleStateUpdate(schema.StopReasonEndTurn)); err != nil {
			return nil, err
		}
	}

	return &schema.PromptResponse{
		MessageID: userMessageID,
	}, nil
}

func newUUID() string {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant RFC 4122

	var buf [36]byte
	hex.Encode(buf[0:8], b[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], b[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], b[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], b[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], b[10:16])
	return string(buf[:])
}

func run(ctx context.Context, in io.Reader, out io.Writer) error {
	return acp.RunAgent(ctx, &EchoAgent{}, in, out)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(os.Stderr, "echo-agent error: %v\n", err)
		os.Exit(1)
	}
}

