package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

func newUUID() string {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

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

// DuetAgent is an in-process reference agent demonstrating streaming ACP v2 turns.
type DuetAgent struct {
	acp.UnimplementedAgent
	mu   sync.RWMutex
	conn *acp.AgentSideConnection
}

var (
	_ acp.Agent          = (*DuetAgent)(nil)
	_ acp.AgentConnector = (*DuetAgent)(nil)
)

func (a *DuetAgent) OnConnect(conn *acp.AgentSideConnection) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conn = conn
}

func (a *DuetAgent) connection() *acp.AgentSideConnection {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn
}

func (a *DuetAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "in-process-duet-agent",
			Title:   "ACP v2 Duet In-Process Agent",
			Version: acp.Version,
		},
		Capabilities: &schema.AgentCapabilities{
			Session: &schema.SessionCapabilities{
				Prompt: &schema.PromptCapabilities{},
			},
		},
	}, nil
}

func (a *DuetAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return &schema.NewSessionResponse{
		SessionID: "sess-" + newUUID(),
	}, nil
}

func (a *DuetAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	userMessageID := "msg-" + newUUID()
	agentMessageID := "msg-" + newUUID()

	conn := a.connection()
	if conn == nil {
		return nil, errors.New("agent not connected to a peer")
	}

	sendUpdate := func(u schema.SessionUpdate) error {
		return conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
			SessionID: req.SessionID,
			Update:    schema.AnySessionUpdate{Update: u},
		})
	}

	// 1. Emit running state
	if err := sendUpdate(schema.NewRunningStateUpdate()); err != nil {
		return nil, err
	}

	// 2. Emit user message update
	if err := sendUpdate(schema.UserMessageUpdate{
		SessionUpdate: "user_message",
		MessageID:     userMessageID,
		Content:       req.Prompt,
	}); err != nil {
		return nil, err
	}

	// Extract prompt text
	var promptText strings.Builder
	for _, block := range req.Prompt {
		if tb, ok := block.Block.(schema.TextContentBlock); ok {
			promptText.WriteString(tb.Text)
		}
	}
	text := promptText.String()

	// 3. Emit thought reasoning chunk
	if err := sendUpdate(schema.AgentThoughtChunk{
		SessionUpdate: "agent_thought_chunk",
		MessageID:     agentMessageID,
		Content: schema.AnyContentBlock{
			Block: schema.TextContentBlock{
				Type: "text",
				Text: fmt.Sprintf("Analyzing input %q in-process...", text),
			},
		},
	}); err != nil {
		return nil, err
	}

	// 4. Emit streaming chunks
	chunk1 := fmt.Sprintf("Echoing: [%s] | ", text)
	chunk2 := "duet turn completed successfully!"

	for _, piece := range []string{chunk1, chunk2} {
		if err := sendUpdate(schema.AgentMessageChunk{
			SessionUpdate: "agent_message_chunk",
			MessageID:     agentMessageID,
			Content: schema.AnyContentBlock{
				Block: schema.TextContentBlock{
					Type: "text",
					Text: piece,
				},
			},
		}); err != nil {
			return nil, err
		}
	}

	// 5. Emit idle state with stopReason end_turn
	if err := sendUpdate(schema.NewIdleStateUpdate(schema.StopReasonEndTurn)); err != nil {
		return nil, err
	}

	return &schema.PromptResponse{
		MessageID: userMessageID,
	}, nil
}

// TurnRecord holds observed data for a conversation turn.
type TurnRecord struct {
	TurnIndex   int
	Prompt      string
	Thought     string
	Chunks      []string
	FinalState  string
	StopReason  string
	CompletedAt time.Time
}

// DuetClient is an in-process ACP v2 client implementation.
type DuetClient struct {
	acp.UnimplementedClient
	out    io.Writer
	logger *slog.Logger
}

var _ acp.Client = (*DuetClient)(nil)

func executeTurn(ctx context.Context, clientConn *acp.ClientSideConnection, sessionID string, turnNum int, promptText string, out io.Writer, logger *slog.Logger) (*TurnRecord, error) {
	logger.Info("Starting conversation turn", "turn", turnNum, "prompt", promptText)
	fmt.Fprintf(out, "\n--- Turn %d: User > %s ---\n", turnNum, promptText)

	updatesCh, cancelSub := clientConn.SubscribeUpdates(sessionID)
	defer cancelSub()

	req := schema.PromptRequest{
		SessionID: sessionID,
		Prompt: []schema.AnyContentBlock{
			{
				Block: schema.TextContentBlock{
					Type: "text",
					Text: promptText,
				},
			},
		},
	}

	resp, err := clientConn.Prompt(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("prompt failed: %w", err)
	}
	logger.Info("Prompt accepted by agent", "message_id", resp.MessageID)

	rec := &TurnRecord{
		TurnIndex: turnNum,
		Prompt:    promptText,
	}

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case update, ok := <-updatesCh:
			if !ok {
				return nil, errors.New("update stream closed before idle state")
			}
			switch u := update.(type) {
			case schema.AgentThoughtChunk:
				if tb, ok := u.Content.Block.(schema.TextContentBlock); ok {
					rec.Thought = tb.Text
					fmt.Fprintf(out, "| Agent Thought: %s\n", tb.Text)
					logger.Debug("Agent thought received", "thought", tb.Text)
				}
			case schema.AgentMessageChunk:
				if tb, ok := u.Content.Block.(schema.TextContentBlock); ok {
					rec.Chunks = append(rec.Chunks, tb.Text)
					fmt.Fprintf(out, "| Agent Chunk: %s\n", tb.Text)
					logger.Debug("Agent chunk received", "chunk", tb.Text)
				}
			case schema.StateUpdate:
				rec.FinalState = string(u.State)
				if u.StopReason != nil {
					rec.StopReason = string(*u.StopReason)
				}
				logger.Info("State update received", "state", u.State, "stop_reason", rec.StopReason)
				if u.State == schema.SessionStateIdle {
					rec.CompletedAt = time.Now()
					fmt.Fprintf(out, "| State: %s (stop_reason: %s)\n", u.State, rec.StopReason)
					return rec, nil
				}
			}
		}
	}
}

// RunDuet executes the full in-process Duet runner without OS pipes.
func RunDuet(ctx context.Context, out io.Writer, logger *slog.Logger) error {
	if out == nil {
		out = os.Stdout
	}
	if logger == nil {
		logger = slog.Default()
	}

	// 1. Create linked in-memory transport pair
	agentTransport, clientTransport := transport.NewMemoryTransportPair()
	defer func() {
		_ = agentTransport.Close()
		_ = clientTransport.Close()
	}()

	// 2. Run AgentSideConnection and ClientSideConnection in-process
	agent := &DuetAgent{}
	agentConn := acp.NewAgentSideConnection(agent, agentTransport)
	defer func() {
		_ = agentConn.Close()
	}()

	client := &DuetClient{out: out, logger: logger}
	clientConn := acp.ConnectToAgentWithTransport(client, clientTransport)
	defer func() {
		_ = clientConn.Close()
	}()

	// 3. Handshake: Initialize
	logger.Info("Starting ACP v2 initialization handshake over in-memory transport")
	initResp, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "duet-client",
			Title:   "ACP v2 Duet In-Process Client",
			Version: acp.Version,
		},
		Capabilities: &schema.ClientCapabilities{},
	})
	if err != nil {
		return fmt.Errorf("duet initialize failed: %w", err)
	}
	logger.Info("Initialized with agent", "agent_name", initResp.Info.Name, "protocol_version", initResp.ProtocolVersion)

	// 4. Session Creation: session/new
	sessionResp, err := clientConn.NewSession(ctx, schema.NewSessionRequest{
		Cwd: "/workspace/duet",
	})
	if err != nil {
		return fmt.Errorf("duet session/new failed: %w", err)
	}
	logger.Info("Session created", "session_id", sessionResp.SessionID)

	// 5. Multi-turn stream execution and assertions
	prompts := []string{
		"Hello from in-process duet runner!",
		"Tell me about ACP v2 streaming architecture.",
		"Goodbye and thank you!",
	}

	var records []*TurnRecord
	for i, p := range prompts {
		rec, err := executeTurn(ctx, clientConn, sessionResp.SessionID, i+1, p, out, logger)
		if err != nil {
			return fmt.Errorf("turn %d failed: %w", i+1, err)
		}

		if len(rec.Chunks) == 0 {
			return fmt.Errorf("turn %d expected message chunks, got none", i+1)
		}
		if rec.FinalState != string(schema.SessionStateIdle) {
			return fmt.Errorf("turn %d expected final state 'idle', got %q", i+1, rec.FinalState)
		}
		if rec.StopReason != string(schema.StopReasonEndTurn) {
			return fmt.Errorf("turn %d expected stopReason 'end_turn', got %q", i+1, rec.StopReason)
		}

		fullMessage := strings.Join(rec.Chunks, "")
		if !strings.Contains(fullMessage, p) {
			return fmt.Errorf("turn %d expected chunk output to contain %q, got %q", i+1, p, fullMessage)
		}

		records = append(records, rec)
	}

	// 6. Log all conversation turns summary
	fmt.Fprintln(out, "\n========================================================")
	fmt.Fprintf(out, "ACP v2 Duet In-Process Runner Completed Successfully!\n")
	fmt.Fprintf(out, "Total Conversation Turns: %d\n", len(records))
	for _, rec := range records {
		fmt.Fprintf(out, "  Turn %d: prompt=%q, chunks=%d, stop_reason=%s\n",
			rec.TurnIndex, rec.Prompt, len(rec.Chunks), rec.StopReason)
	}
	fmt.Fprintln(out, "========================================================")

	logger.Info("All conversation turns completed and verified successfully", "turns", len(records))
	return nil
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := RunDuet(ctx, os.Stdout, logger); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("Duet execution failed", "err", err)
		os.Exit(1)
	}
}
