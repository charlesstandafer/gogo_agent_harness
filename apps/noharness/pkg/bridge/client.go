package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// ClientConfig configures a single ACP client run against an agent binary or
// explicit transport.
type ClientConfig struct {
	Binary              string
	Args                []string
	Cwd                 string
	ClientName          string
	ClientVersion       string
	Model               string
	Effort              string
	Prompt              string
	McpServers          []schema.AnyMcpServer
	ListModelsOnly      bool
	AllowLegacyProtocol bool
	LogDir              string
	Transport           transport.Transport // optional; if nil, spawns Binary + Args
}

// ConfigTransition records one session/set_config_option attempt and outcome.
type ConfigTransition struct {
	Timestamp      string `json:"timestamp"`
	ConfigID       string `json:"configId"`
	PreviousValue  any    `json:"previousValue,omitempty"`
	RequestedValue string `json:"requestedValue"`
	Applied        bool   `json:"applied"`
	Error          string `json:"error,omitempty"`
}

// TimestampedChunk records a single streamed chunk with its arrival timestamp.
type TimestampedChunk struct {
	Timestamp string `json:"timestamp"`
	Text      string `json:"text"`
}

// ToolExecution captures granular lifecycle telemetry for one bash/tool call.
type ToolExecution struct {
	ToolCallID  string             `json:"toolCallId"`
	Name        string             `json:"name,omitempty"`
	Title       string             `json:"title,omitempty"`
	Kind        string             `json:"kind,omitempty"`
	Status      string             `json:"status"`
	RawInput    any                `json:"rawInput,omitempty"`
	RawOutput   any                `json:"rawOutput,omitempty"`
	Chunks      []TimestampedChunk `json:"chunks,omitempty"`
	FinalOutput string             `json:"finalOutput,omitempty"`
	StartedAt   string             `json:"startedAt"`
	CompletedAt string             `json:"completedAt,omitempty"`
	DurationMs  int64              `json:"durationMs,omitempty"`

	startTime time.Time
}

// GranularEvent is one chronological record written to the run's events.jsonl.
type GranularEvent struct {
	Timestamp string         `json:"timestamp"`
	Kind      string         `json:"kind"`
	Data      map[string]any `json:"data,omitempty"`
}

// ClientReport captures complete session telemetry: agent/model discovery,
// model & effort choices, config transitions, bash/tool executions, streamed
// thoughts & responses, usage, and paths to granular log artifacts.
type ClientReport struct {
	Timestamp         string                `json:"timestamp"`
	AgentInfo         schema.Implementation `json:"agentInfo"`
	ProtocolVersion   int                   `json:"protocolVersion"`
	SessionID         string                `json:"sessionId"`
	Models            *schema.SessionModels `json:"models,omitempty"`
	ConfigOptions     []schema.ConfigOption `json:"configOptions,omitempty"`
	ConfigTransitions []ConfigTransition    `json:"configTransitions,omitempty"`
	SelectedModel     string                `json:"selectedModel,omitempty"`
	SelectedEffort    string                `json:"selectedEffort,omitempty"`
	PromptText        string                `json:"promptText,omitempty"`
	ResponseText      string                `json:"responseText,omitempty"`
	ThoughtText       string                `json:"thoughtText,omitempty"`
	ToolExecutions    []ToolExecution       `json:"toolExecutions,omitempty"`
	StopReason        schema.StopReason     `json:"stopReason,omitempty"`
	Usage             *schema.Usage         `json:"usage,omitempty"`
	UpdateCounts      map[string]int        `json:"updateCounts"`
	DurationMs        int64                 `json:"durationMs"`
	ReportLogPath     string                `json:"reportLogPath,omitempty"`
	EventsLogPath     string                `json:"eventsLogPath,omitempty"`
	WireLogPath       string                `json:"wireLogPath,omitempty"`
}

// StreamClient implements acp.Client to collect streaming session updates,
// granular tool/bash execution traces, and chronological events.
type StreamClient struct {
	acp.UnimplementedClient

	out io.Writer

	mu            sync.Mutex
	responseBuf   strings.Builder
	thoughtBuf    strings.Builder
	updateCounts  map[string]int
	configOptions []schema.ConfigOption
	toolOrder     []string
	tools         map[string]*ToolExecution
	events        []GranularEvent
	lastState     schema.SessionState
	lastStop      schema.StopReason
}

var _ acp.Client = (*StreamClient)(nil)

// NewStreamClient creates a StreamClient writing human-readable streaming text to out.
func NewStreamClient(out io.Writer) *StreamClient {
	if out == nil {
		out = io.Discard
	}
	return &StreamClient{
		out:          out,
		updateCounts: make(map[string]int),
		tools:        make(map[string]*ToolExecution),
	}
}

// RecordEvent appends a structured chronological event to the client's log.
func (c *StreamClient) RecordEvent(kind string, data map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, GranularEvent{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Kind:      kind,
		Data:      data,
	})
}

// RequestPermission selects the first allow option during non-interactive runs
// and logs the decision.
func (c *StreamClient) RequestPermission(_ context.Context, req schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error) {
	if len(req.Options) == 0 {
		c.RecordEvent("permission_request", map[string]any{"outcome": "cancelled"})
		return &schema.RequestPermissionResponse{
			Outcome: schema.AnyPermissionOutcome{Outcome: schema.DeniedOutcome{Outcome: "cancelled"}},
		}, nil
	}
	chosen := req.Options[0].OptionID
	for _, opt := range req.Options {
		if strings.Contains(strings.ToLower(string(opt.Kind)), "allow") ||
			strings.Contains(strings.ToLower(opt.OptionID), "allow") {
			chosen = opt.OptionID
			break
		}
	}
	toolID := ""
	if req.ToolCall != nil {
		toolID = req.ToolCall.ToolCallID
	}
	c.RecordEvent("permission_request", map[string]any{
		"toolCallId": toolID,
		"selected":   chosen,
	})
	return &schema.RequestPermissionResponse{
		Outcome: schema.AnyPermissionOutcome{
			Outcome: schema.AllowedOutcome{Outcome: "selected", OptionID: chosen},
		},
	}, nil
}

// SessionUpdate records all incoming updates, tool/bash execution traces, and
// chronological events.
func (c *StreamClient) SessionUpdate(_ context.Context, notif schema.UpdateSessionNotification) error {
	if notif.Update.Update == nil {
		return nil
	}
	now := time.Now().UTC()
	ts := now.Format(time.RFC3339Nano)
	kind := notif.Update.Update.SessionUpdateKind()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.updateCounts[kind]++

	switch u := notif.Update.Update.(type) {
	case schema.AgentMessageChunk:
		if text := blockText(u.Content); text != "" {
			c.responseBuf.WriteString(text)
			c.events = append(c.events, GranularEvent{
				Timestamp: ts,
				Kind:      "message_chunk",
				Data:      map[string]any{"text": text},
			})
			_, _ = fmt.Fprint(c.out, text)
		}
	case schema.AgentThoughtChunk:
		if text := blockText(u.Content); text != "" {
			c.thoughtBuf.WriteString(text)
			c.events = append(c.events, GranularEvent{
				Timestamp: ts,
				Kind:      "thought_chunk",
				Data:      map[string]any{"text": text},
			})
		}
	case schema.ToolCallStart:
		c.recordToolUpdateLocked(now, ts, u.ToolCallID, "", u.Title, u.Kind, u.Status, u.RawInput, nil, u.Content)
	case schema.ToolCallUpdate:
		c.recordToolUpdateLocked(now, ts, u.ToolCallID, u.Name, u.Title, u.Kind, u.Status, u.RawInput, u.RawOutput, u.Content)
	case schema.ToolCallContentChunkUpdate:
		text := toolCallContentText(u.Content)
		if text != "" {
			te := c.ensureToolLocked(now, ts, u.ToolCallID)
			te.Chunks = append(te.Chunks, TimestampedChunk{Timestamp: ts, Text: text})
			c.events = append(c.events, GranularEvent{
				Timestamp: ts,
				Kind:      "tool_chunk",
				Data:      map[string]any{"toolCallId": u.ToolCallID, "text": text},
			})
		}
	case schema.StateUpdate:
		c.lastState = u.State
		data := map[string]any{"state": string(u.State)}
		if u.StopReason != nil {
			c.lastStop = *u.StopReason
			data["stopReason"] = string(*u.StopReason)
		}
		c.events = append(c.events, GranularEvent{Timestamp: ts, Kind: "state_update", Data: data})
	case schema.ConfigOptionUpdate:
		c.configOptions = u.ConfigOptions
		c.events = append(c.events, GranularEvent{
			Timestamp: ts,
			Kind:      "config_option_update",
			Data:      map[string]any{"count": len(u.ConfigOptions)},
		})
	case schema.UsageUpdate:
		c.events = append(c.events, GranularEvent{
			Timestamp: ts,
			Kind:      "usage_update",
			Data:      map[string]any{"used": u.Used, "size": u.Size, "cost": u.Cost},
		})
	default:
		c.events = append(c.events, GranularEvent{Timestamp: ts, Kind: kind})
	}
	return nil
}

func (c *StreamClient) ensureToolLocked(now time.Time, ts, id string) *ToolExecution {
	te, ok := c.tools[id]
	if !ok {
		te = &ToolExecution{
			ToolCallID: id,
			StartedAt:  ts,
			startTime:  now,
		}
		c.tools[id] = te
		c.toolOrder = append(c.toolOrder, id)
	}
	return te
}

func (c *StreamClient) recordToolUpdateLocked(
	now time.Time,
	ts, id, name, title, kind, status string,
	rawInput, rawOutput any,
	content []schema.AnyToolCallContent,
) {
	_, existed := c.tools[id]
	te := c.ensureToolLocked(now, ts, id)
	if name != "" {
		te.Name = name
	}
	if title != "" {
		te.Title = title
	}
	if kind != "" {
		te.Kind = kind
	}
	if status != "" {
		te.Status = status
	}
	if rawInput != nil {
		te.RawInput = rawInput
	}
	if rawOutput != nil {
		te.RawOutput = rawOutput
	}
	if len(content) > 0 {
		var parts []string
		for _, item := range content {
			if txt := toolCallContentText(item); txt != "" {
				parts = append(parts, txt)
			}
		}
		if len(parts) > 0 {
			te.FinalOutput = strings.Join(parts, "")
		}
	}

	evKind := "tool_update"
	if !existed {
		evKind = "tool_start"
	} else if status == "completed" || status == "failed" {
		evKind = "tool_end"
		te.CompletedAt = ts
		te.DurationMs = now.Sub(te.startTime).Milliseconds()
	}

	c.events = append(c.events, GranularEvent{
		Timestamp: ts,
		Kind:      evKind,
		Data: map[string]any{
			"toolCallId": id,
			"name":       te.Name,
			"title":      te.Title,
			"status":     te.Status,
			"rawInput":   te.RawInput,
			"rawOutput":  te.RawOutput,
			"output":     te.FinalOutput,
			"durationMs": te.DurationMs,
		},
	})
}

// ResponseText returns the accumulated agent message text.
func (c *StreamClient) ResponseText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.responseBuf.String()
}

// ThoughtText returns the accumulated agent thought text.
func (c *StreamClient) ThoughtText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.thoughtBuf.String()
}

// ToolExecutions returns a copy of all recorded tool/bash executions in order.
func (c *StreamClient) ToolExecutions() []ToolExecution {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ToolExecution, 0, len(c.toolOrder))
	for _, id := range c.toolOrder {
		te := *c.tools[id]
		if len(te.Chunks) > 0 {
			cp := make([]TimestampedChunk, len(te.Chunks))
			copy(cp, te.Chunks)
			te.Chunks = cp
		}
		out = append(out, te)
	}
	return out
}

// Events returns a defensive copy of all recorded chronological events.
func (c *StreamClient) Events() []GranularEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]GranularEvent, len(c.events))
	copy(out, c.events)
	return out
}

// UpdateCounts returns a defensive copy of the received sessionUpdate counts.
func (c *StreamClient) UpdateCounts() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]int, len(c.updateCounts))
	for k, v := range c.updateCounts {
		out[k] = v
	}
	return out
}

// RunClient executes an end-to-end ACP client session: initialize, optional
// authenticate, session/new, model/effort selection, optional prompt, and
// granular log persistence (report.json, events.jsonl, wire.jsonl).
func RunClient(ctx context.Context, cfg ClientConfig, out io.Writer) (*ClientReport, error) {
	if out == nil {
		out = io.Discard
	}
	start := time.Now()

	tr := cfg.Transport
	var closer io.Closer
	if tr == nil {
		proc, err := transport.SpawnProcess(ctx, cfg.Binary, cfg.Args)
		if err != nil {
			return nil, fmt.Errorf("spawn acp server %q: %w", cfg.Binary, err)
		}
		tr = proc
		closer = proc
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}

	var (
		wireMu     sync.Mutex
		wireEvents []map[string]any
	)
	observer := func(ev connection.StreamEvent) {
		wireMu.Lock()
		defer wireMu.Unlock()
		wireEvents = append(wireEvents, map[string]any{
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"direction": string(ev.Direction),
			"message":   ev.Message,
		})
	}

	client := NewStreamClient(out)
	conn := acp.ConnectToAgentWithTransport(client, tr, acp.WithConnectionObserver(observer))
	if cfg.AllowLegacyProtocol {
		conn.SetAllowLegacyProtocol(true)
	}
	defer func() { _ = conn.Close() }()

	clientName := cfg.ClientName
	if clientName == "" {
		clientName = "noharness-cli"
	}
	clientVersion := cfg.ClientVersion
	if clientVersion == "" {
		clientVersion = "0.1.0"
	}

	initResp, err := conn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: clientName, Version: clientVersion},
	})
	if err != nil {
		return nil, fmt.Errorf("initialize failed: %w", err)
	}
	info := initResp.EffectiveInfo()
	client.RecordEvent("initialize", map[string]any{
		"agentName":       info.Name,
		"agentVersion":    info.Version,
		"protocolVersion": initResp.ProtocolVersion,
	})

	if len(initResp.AuthMethods) > 0 {
		methodID := initResp.AuthMethods[0].GetMethodID()
		if methodID != "" {
			if _, err := conn.Authenticate(ctx, schema.LoginAuthRequest{MethodID: methodID}); err != nil {
				return nil, fmt.Errorf("authenticate (%s) failed: %w", methodID, err)
			}
			client.RecordEvent("authenticate", map[string]any{"methodId": methodID})
		}
	}

	cwd := cfg.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	mcpServers := cfg.McpServers
	if mcpServers == nil {
		mcpServers = []schema.AnyMcpServer{}
	}
	sessResp, err := conn.NewSession(ctx, schema.NewSessionRequest{
		Cwd:        cwd,
		McpServers: mcpServers,
	})
	if err != nil {
		return nil, fmt.Errorf("session/new failed: %w", err)
	}

	report := &ClientReport{
		Timestamp:       time.Now().UTC().Format(time.RFC3339),
		AgentInfo:       info,
		ProtocolVersion: initResp.ProtocolVersion,
		SessionID:       sessResp.SessionID,
		Models:          sessResp.Models,
		ConfigOptions:   sessResp.ConfigOptions,
		PromptText:      cfg.Prompt,
	}
	client.RecordEvent("session_new", map[string]any{
		"sessionId":      sessResp.SessionID,
		"cwd":            cwd,
		"modelCount":     modelCount(sessResp.Models),
		"mcpServerCount": len(mcpServers),
	})

	if cfg.Model != "" {
		tr := applyConfigOption(ctx, conn, sessResp.SessionID, "model", cfg.Model, report)
		report.ConfigTransitions = append(report.ConfigTransitions, tr)
		client.RecordEvent("config_set", map[string]any{
			"configId":  tr.ConfigID,
			"requested": tr.RequestedValue,
			"previous":  tr.PreviousValue,
			"applied":   tr.Applied,
			"error":     tr.Error,
		})
		if tr.Applied {
			report.SelectedModel = cfg.Model
		}
	}
	if cfg.Effort != "" {
		effortID := "thought_level"
		for _, opt := range report.ConfigOptions {
			if opt.ID == "reasoning_effort" || opt.ID == "thought_level" {
				effortID = opt.ID
				break
			}
		}
		tr := applyConfigOption(ctx, conn, sessResp.SessionID, effortID, cfg.Effort, report)
		report.ConfigTransitions = append(report.ConfigTransitions, tr)
		client.RecordEvent("config_set", map[string]any{
			"configId":  tr.ConfigID,
			"requested": tr.RequestedValue,
			"previous":  tr.PreviousValue,
			"applied":   tr.Applied,
			"error":     tr.Error,
		})
		if tr.Applied {
			report.SelectedEffort = cfg.Effort
		}
	}

	if !cfg.ListModelsOnly && strings.TrimSpace(cfg.Prompt) != "" {
		client.RecordEvent("prompt_sent", map[string]any{"prompt": cfg.Prompt})
		promptResp, err := conn.Prompt(ctx, schema.PromptRequest{
			SessionID: sessResp.SessionID,
			Prompt: []schema.AnyContentBlock{
				{Block: schema.TextContentBlock{Type: "text", Text: cfg.Prompt}},
			},
		})
		if err != nil {
			return nil, fmt.Errorf("session/prompt failed: %w", err)
		}
		report.StopReason = promptResp.StopReason
		report.Usage = promptResp.Usage
		client.RecordEvent("prompt_done", map[string]any{
			"stopReason": string(promptResp.StopReason),
			"usage":      promptResp.Usage,
		})
	}

	report.ResponseText = client.ResponseText()
	report.ThoughtText = client.ThoughtText()
	report.ToolExecutions = client.ToolExecutions()
	report.UpdateCounts = client.UpdateCounts()
	report.DurationMs = time.Since(start).Milliseconds()

	if cfg.LogDir != "" {
		wireMu.Lock()
		wireCopy := make([]map[string]any, len(wireEvents))
		copy(wireCopy, wireEvents)
		wireMu.Unlock()
		if err := writeGranularLogs(cfg.LogDir, report, client.Events(), wireCopy); err != nil {
			return report, fmt.Errorf("write granular logs: %w", err)
		}
	}

	return report, nil
}

func applyConfigOption(
	ctx context.Context,
	conn *acp.ClientSideConnection,
	sessionID, configID, value string,
	report *ClientReport,
) ConfigTransition {
	var prev any
	for _, opt := range report.ConfigOptions {
		if opt.ID == configID {
			prev = opt.CurrentValue
			break
		}
	}
	tr := ConfigTransition{
		Timestamp:      time.Now().UTC().Format(time.RFC3339Nano),
		ConfigID:       configID,
		PreviousValue:  prev,
		RequestedValue: value,
	}
	resp, err := conn.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{
		SessionID: sessionID,
		ConfigID:  configID,
		Type:      "id",
		Value:     value,
	})
	if err != nil {
		tr.Error = err.Error()
		return tr
	}
	tr.Applied = true
	if len(resp.ConfigOptions) > 0 {
		report.ConfigOptions = resp.ConfigOptions
	}
	return tr
}

func modelCount(m *schema.SessionModels) int {
	if m == nil {
		return 0
	}
	return len(m.AvailableModels)
}

func blockText(b schema.AnyContentBlock) string {
	switch blk := b.Block.(type) {
	case schema.TextContentBlock:
		return blk.Text
	case *schema.TextContentBlock:
		if blk != nil {
			return blk.Text
		}
	}
	return ""
}

func toolCallContentText(c schema.AnyToolCallContent) string {
	switch item := c.Content.(type) {
	case schema.ContentToolCallContent:
		return blockText(item.Content)
	case *schema.ContentToolCallContent:
		if item != nil {
			return blockText(item.Content)
		}
	}
	return ""
}

func writeGranularLogs(dir string, report *ClientReport, events []GranularEvent, wire []map[string]any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ts := time.Now().UTC().Format("20060102-150405")
	slug := sanitizeSlug(report.SelectedModel)
	if slug == "" {
		slug = "default"
	}
	base := fmt.Sprintf("acp_%s_%s", slug, ts)

	reportPath := filepath.Join(dir, base+"_report.json")
	eventsPath := filepath.Join(dir, base+"_events.jsonl")
	wirePath := filepath.Join(dir, base+"_wire.jsonl")

	report.ReportLogPath = reportPath
	report.EventsLogPath = eventsPath
	report.WireLogPath = wirePath

	if err := writeNDJSON(eventsPath, events); err != nil {
		return err
	}
	_ = writeNDJSON(filepath.Join(dir, "latest_events.jsonl"), events)

	if err := writeNDJSON(wirePath, wire); err != nil {
		return err
	}
	_ = writeNDJSON(filepath.Join(dir, "latest_wire.jsonl"), wire)

	rawReport, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	rawReport = append(rawReport, '\n')
	if err := os.WriteFile(reportPath, rawReport, 0o600); err != nil {
		return err
	}
	_ = os.WriteFile(filepath.Join(dir, "latest_report.json"), rawReport, 0o600)
	return nil
}

func writeNDJSON[T any](path string, items []T) error {
	var b strings.Builder
	for _, it := range items {
		line, err := json.Marshal(it)
		if err != nil {
			continue
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func sanitizeSlug(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
