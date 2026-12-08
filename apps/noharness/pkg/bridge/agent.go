// Package bridge connects the no-harness engine (pkg/harness) to the Go ACP v2
// SDK (apps/acp-sdk), providing an ACP Agent server, a private Unix-socket MCP
// proxy (avoiding LLM tool-schema bloat), and a reusable ACP Client driver.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/harness"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/provider"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

// ProviderFactory builds a provider.Provider from a session's Config.
type ProviderFactory func(cfg session.Config) (provider.Provider, error)

// AgentOption configures a Bridge Agent.
type AgentOption func(*Agent)

// WithAskPermissions enables ACP RequestPermission prompts before bash tool
// execution. Off by default to match FreeHand's autonomous container model.
func WithAskPermissions(enabled bool) AgentOption {
	return func(a *Agent) {
		a.askPermissions = enabled
	}
}

// WithDefaultConfig sets the base session.Config used for new sessions.
func WithDefaultConfig(cfg session.Config) AgentOption {
	return func(a *Agent) {
		a.defaultCfg = cfg.Clone()
	}
}

// WithAgentInfo overrides the Implementation metadata reported on Initialize.
func WithAgentInfo(name, version string) AgentOption {
	return func(a *Agent) {
		if name != "" {
			a.agentName = name
		}
		if version != "" {
			a.agentVersion = version
		}
	}
}

// WithModels configures the model catalog advertised in session/new and
// session/set_config_option.
func WithModels(models []schema.ModelInfo) AgentOption {
	return func(a *Agent) {
		if len(models) > 0 {
			cp := make([]schema.ModelInfo, len(models))
			copy(cp, models)
			a.models = cp
		}
	}
}

// WithProviders configures the provider list advertised by providers/list.
func WithProviders(providers []schema.ProviderInfo) AgentOption {
	return func(a *Agent) {
		if len(providers) > 0 {
			cp := make([]schema.ProviderInfo, len(providers))
			copy(cp, providers)
			a.providers = cp
		}
	}
}

// WithHomeDir configures the user home directory searched for AGENTS.md,
// skills/, and commands/ when starting new sessions.
func WithHomeDir(dir string) AgentOption {
	return func(a *Agent) {
		a.homeDir = dir
	}
}

type managedSession struct {
	sess        *session.Session
	engine      *harness.Engine
	mcpProxy    *MCPProxy
	editorState session.EditorState

	mu       sync.Mutex
	active   bool
	cancelFn context.CancelFunc
	doneCh   chan struct{}
}

// Agent exposes the no-harness Engine as an ACP v2 Agent.
type Agent struct {
	acp.UnimplementedAgent

	store          *session.Store
	factory        ProviderFactory
	defaultCfg     session.Config
	homeDir        string
	askPermissions bool
	agentName      string
	agentVersion   string
	models         []schema.ModelInfo
	providers      []schema.ProviderInfo

	mu       sync.Mutex
	conn     *acp.AgentSideConnection
	sessions map[string]*managedSession
}

var (
	_ acp.Agent          = (*Agent)(nil)
	_ acp.AgentConnector = (*Agent)(nil)
)

// NewAgent constructs an ACP v2 Agent backed by store and factory.
func NewAgent(store *session.Store, factory ProviderFactory, opts ...AgentOption) (*Agent, error) {
	if store == nil {
		return nil, errors.New("session store must not be nil")
	}
	if factory == nil {
		return nil, errors.New("provider factory must not be nil")
	}
	cwd, _ := os.Getwd()
	a := &Agent{
		store:        store,
		factory:      factory,
		defaultCfg:   session.DefaultConfig(cwd),
		agentName:    "noharness",
		agentVersion: "0.1.0",
		sessions:     make(map[string]*managedSession),
	}
	for _, opt := range opts {
		opt(a)
	}
	return a, nil
}

// OnConnect receives the AgentSideConnection once wired to a transport.
func (a *Agent) OnConnect(conn *acp.AgentSideConnection) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conn = conn
}

func (a *Agent) connection() *acp.AgentSideConnection {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.conn
}

// Initialize negotiates ACP v2 capabilities.
func (a *Agent) Initialize(_ context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	ver := acp.ProtocolVersion
	if req.ProtocolVersion == 1 {
		ver = 1
	}
	return &schema.InitializeResponse{
		ProtocolVersion: ver,
		Info: schema.Implementation{
			Name:    a.agentName,
			Version: a.agentVersion,
		},
		Capabilities: &schema.AgentCapabilities{
			Session: &schema.SessionCapabilities{
				Fork:   &schema.SessionForkCapabilities{},
				Delete: &schema.SessionDeleteCapabilities{},
				Mcp: &schema.McpCapabilities{
					Stdio: true,
					HTTP:  true,
				},
			},
			Providers: &schema.ProvidersCapabilities{},
		},
	}, nil
}

// Close cancels all active turns and shuts down all session MCP proxies.
func (a *Agent) Close() error {
	a.mu.Lock()
	sessions := make([]*managedSession, 0, len(a.sessions))
	for id, ms := range a.sessions {
		sessions = append(sessions, ms)
		delete(a.sessions, id)
	}
	a.mu.Unlock()

	var firstErr error
	for _, ms := range sessions {
		ms.cancelActive()
		if ms.mcpProxy != nil {
			if err := ms.mcpProxy.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// ListProviders returns the configured provider options.
func (a *Agent) ListProviders(_ context.Context, _ schema.ListProvidersRequest) (*schema.ListProvidersResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.providers) > 0 {
		cp := make([]schema.ProviderInfo, len(a.providers))
		copy(cp, a.providers)
		return &schema.ListProvidersResponse{Providers: cp}, nil
	}
	return &schema.ListProvidersResponse{
		Providers: []schema.ProviderInfo{
			{
				ID:      a.defaultCfg.Provider,
				Name:    a.defaultCfg.Provider,
				APIType: a.defaultCfg.Provider,
				BaseURL: a.defaultCfg.APIBase,
			},
		},
	}, nil
}

// SetProvider updates the default provider base URL / API type for new sessions.
func (a *Agent) SetProvider(_ context.Context, req schema.SetProviderRequest) (*schema.SetProviderResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if req.ProviderID != "" {
		a.defaultCfg.Provider = req.ProviderID
	}
	if req.BaseURL != "" {
		a.defaultCfg.APIBase = req.BaseURL
	}
	return &schema.SetProviderResponse{}, nil
}

// NewSession creates a persistent session directory and wires a no-harness Engine.
func (a *Agent) NewSession(_ context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	cfg := a.defaultCfg.Clone()
	if req.Cwd != "" {
		cfg.Workdir = req.Cwd
	}
	sess, err := a.store.Create(cfg)
	if err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	ms, err := a.attachSession(sess, req.McpServers)
	if err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	availModels := a.availableModels(ms.sess.Config.Model)
	return &schema.NewSessionResponse{
		SessionID:     sess.ID,
		ConfigOptions: a.sessionConfigOptions(ms.sess.Config),
		Models: &schema.SessionModels{
			CurrentModelID:  sess.Config.Model,
			AvailableModels: availModels,
		},
	}, nil
}

// ListSessions enumerates persisted sessions from the store.
func (a *Agent) ListSessions(_ context.Context, _ schema.ListSessionsRequest) (*schema.ListSessionsResponse, error) {
	metas, err := a.store.List()
	if err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	out := make([]schema.SessionInfo, 0, len(metas))
	for _, m := range metas {
		out = append(out, schema.SessionInfo{
			SessionID: m.SessionID,
			CreatedAt: time.Unix(m.CreatedAtUnix, 0).UTC().Format(time.RFC3339),
			UpdatedAt: time.Unix(m.UpdatedAtUnix, 0).UTC().Format(time.RFC3339),
		})
	}
	return &schema.ListSessionsResponse{Sessions: out}, nil
}

// ForkSession clones an existing session directory into a new session ID.
func (a *Agent) ForkSession(_ context.Context, req schema.ForkSessionRequest) (*schema.ForkSessionResponse, error) {
	forked, err := a.store.Fork(req.SessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) {
			return nil, connection.NewInvalidParamsError(err.Error())
		}
		return nil, connection.NewInternalError(err.Error())
	}
	if req.Cwd != "" {
		forked.Config.Workdir = req.Cwd
		_ = forked.SaveConfig()
	}
	if _, err := a.attachSession(forked, req.McpServers); err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	return &schema.ForkSessionResponse{SessionID: forked.ID}, nil
}

// ResumeSession loads a session from disk and replays its journal via SessionUpdate.
func (a *Agent) ResumeSession(ctx context.Context, req schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error) {
	sess, err := a.store.Open(req.SessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) {
			return nil, connection.NewInvalidParamsError(err.Error())
		}
		return nil, connection.NewInternalError(err.Error())
	}
	if _, err := a.attachSession(sess, req.McpServers); err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	a.replayJournal(ctx, sess)
	return &schema.ResumeSessionResponse{}, nil
}

// CloseSession detaches an active session and closes its MCP proxy if present.
func (a *Agent) CloseSession(_ context.Context, req schema.CloseSessionRequest) (*schema.CloseSessionResponse, error) {
	a.mu.Lock()
	ms, ok := a.sessions[req.SessionID]
	if ok {
		delete(a.sessions, req.SessionID)
	}
	a.mu.Unlock()
	if ok {
		ms.cancelActive()
		if ms.mcpProxy != nil {
			_ = ms.mcpProxy.Close()
		}
	}
	return &schema.CloseSessionResponse{}, nil
}

// DeleteSession closes and deletes a persisted session from disk.
func (a *Agent) DeleteSession(ctx context.Context, req schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error) {
	_, _ = a.CloseSession(ctx, schema.CloseSessionRequest{SessionID: req.SessionID})
	if err := a.store.Delete(req.SessionID); err != nil {
		if errors.Is(err, session.ErrSessionNotFound) {
			return nil, connection.NewInvalidParamsError(err.Error())
		}
		return nil, connection.NewInternalError(err.Error())
	}
	return &schema.DeleteSessionResponse{}, nil
}

// SetConfigOption updates model or reasoning_effort in the session's config.json.
func (a *Agent) SetConfigOption(_ context.Context, req schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error) {
	ms, err := a.getSession(req.SessionID)
	if err != nil {
		return nil, connection.NewInvalidParamsError(err.Error())
	}
	valStr, _ := req.Value.(string)
	switch req.ConfigID {
	case "model":
		if valStr == "" {
			return nil, connection.NewInvalidParamsError("model value must be a non-empty string")
		}
		ms.sess.Config.Model = valStr
	case "thought_level", "reasoning_effort":
		ms.sess.Config.ReasoningEffort = valStr
	default:
		return nil, connection.NewInvalidParamsError(fmt.Sprintf("unknown config option %q", req.ConfigID))
	}
	if err := ms.sess.SaveConfig(); err != nil {
		return nil, connection.NewInternalError(err.Error())
	}
	if prov, err := a.factory(ms.sess.Config); err == nil {
		ms.engine.SetProvider(prov)
	}
	return &schema.SetSessionConfigOptionResponse{
		ConfigOptions: a.sessionConfigOptions(ms.sess.Config),
	}, nil
}

// Prompt executes one turn on the session's no-harness Engine, streaming live
// SessionUpdate notifications and returning StopReason on completion.
func (a *Agent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, connection.NewInvalidParamsError(err.Error())
	}
	ms, err := a.getSession(req.SessionID)
	if err != nil {
		return nil, connection.NewInvalidParamsError(err.Error())
	}

	text := extractPromptText(req.Prompt)
	if strings.TrimSpace(text) == "" {
		return nil, connection.NewInvalidParamsError("prompt contains no text content")
	}

	turnCtx, cancel := context.WithCancel(ctx)
	ms.mu.Lock()
	if ms.active {
		ms.mu.Unlock()
		cancel()
		return nil, connection.NewInvalidParamsError("a prompt is already running in this session")
	}
	ms.active = true
	ms.cancelFn = cancel
	ms.doneCh = make(chan struct{})
	ms.mu.Unlock()

	defer func() {
		cancel()
		ms.mu.Lock()
		ms.active = false
		ms.cancelFn = nil
		close(ms.doneCh)
		ms.mu.Unlock()
	}()

	a.sendUpdate(ctx, req.SessionID, schema.NewRunningStateUpdate())

	res, err := ms.engine.RunTurn(turnCtx, text)
	if err != nil {
		a.sendUpdate(context.Background(), req.SessionID, schema.NewIdleStateUpdate(schema.StopReasonEndTurn))
		return nil, connection.NewInternalError(err.Error())
	}

	stopReason := mapStopReason(res.StopReason)
	a.sendUpdate(context.Background(), req.SessionID, schema.NewIdleStateUpdate(stopReason))

	return &schema.PromptResponse{
		MessageID:  fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		StopReason: stopReason,
		Usage: &schema.Usage{
			InputTokens:  uint64(max(0, ms.sess.Meta.InputTokens)),
			OutputTokens: uint64(max(0, ms.sess.Meta.OutputTokens)),
			TotalTokens:  uint64(max(0, ms.sess.Meta.InputTokens+ms.sess.Meta.OutputTokens)),
		},
	}, nil
}

// CancelSession cancels any active prompt turn on the given session.
func (a *Agent) CancelSession(_ context.Context, notif schema.CancelSessionNotification) error {
	ms, err := a.getSession(notif.SessionID)
	if err != nil {
		return nil
	}
	ms.cancelActive()
	return nil
}

// DidOpen records the opened document URI in .state/editor_state.json without
// modifying the model's system prompt.
func (a *Agent) DidOpen(_ context.Context, notif schema.DidOpenDocumentNotification) error {
	a.updateAllEditorStates(func(st *session.EditorState) {
		if !containsString(st.OpenURIs, notif.URI) {
			st.OpenURIs = append(st.OpenURIs, notif.URI)
		}
		if st.Versions == nil {
			st.Versions = map[string]int{}
		}
		st.Versions[notif.URI] = notif.Version
	})
	return nil
}

// DidClose removes a closed document URI from .state/editor_state.json.
func (a *Agent) DidClose(_ context.Context, notif schema.DidCloseDocumentNotification) error {
	a.updateAllEditorStates(func(st *session.EditorState) {
		filtered := st.OpenURIs[:0]
		for _, u := range st.OpenURIs {
			if u != notif.URI {
				filtered = append(filtered, u)
			}
		}
		st.OpenURIs = filtered
		delete(st.Versions, notif.URI)
	})
	return nil
}

// DidFocus records the focused document URI in .state/editor_state.json.
func (a *Agent) DidFocus(_ context.Context, notif schema.DidFocusDocumentNotification) error {
	a.updateAllEditorStates(func(st *session.EditorState) {
		st.FocusedURI = notif.URI
	})
	return nil
}

func (a *Agent) updateAllEditorStates(fn func(*session.EditorState)) {
	a.mu.Lock()
	list := make([]*managedSession, 0, len(a.sessions))
	for _, ms := range a.sessions {
		list = append(list, ms)
	}
	a.mu.Unlock()
	for _, ms := range list {
		ms.mu.Lock()
		fn(&ms.editorState)
		st := ms.editorState
		ms.mu.Unlock()
		_ = ms.sess.WriteEditorState(st)
	}
}

func (a *Agent) attachSession(sess *session.Session, mcpServers []schema.AnyMcpServer) (*managedSession, error) {
	prov, err := a.factory(sess.Config)
	if err != nil {
		return nil, fmt.Errorf("create provider: %w", err)
	}

	var opts []harness.Option
	opts = append(opts, harness.WithEventSink(a.makeEventSink(sess.ID)))
	if a.homeDir != "" {
		opts = append(opts, harness.WithHomeDir(a.homeDir))
	}

	if a.askPermissions {
		opts = append(opts, harness.WithPermissionCheck(a.makePermissionCheck(sess.ID)))
	}

	var proxy *MCPProxy
	supportedMCP := filterSupportedMcpServers(mcpServers)
	if len(supportedMCP) > 0 {
		sockPath := filepath.Join(sess.Dir, ".state", "mcp.sock")
		p, err := NewMCPProxy(sockPath, a.connection(), supportedMCP)
		if err != nil {
			return nil, fmt.Errorf("start mcp proxy: %w", err)
		}
		proxy = p
		opts = append(opts, harness.WithExtraEnv("GOGO_MCP_SOCK="+sockPath))
		if names := mcpServerNames(supportedMCP); len(names) > 0 {
			opts = append(opts, harness.WithMCPServerNames(names...))
		}
	}

	eng, err := harness.NewEngine(sess, prov, opts...)
	if err != nil {
		if proxy != nil {
			_ = proxy.Close()
		}
		return nil, fmt.Errorf("create engine: %w", err)
	}

	ms := &managedSession{
		sess:     sess,
		engine:   eng,
		mcpProxy: proxy,
	}
	a.mu.Lock()
	a.sessions[sess.ID] = ms
	a.mu.Unlock()
	return ms, nil
}

func (a *Agent) getSession(id string) (*managedSession, error) {
	a.mu.Lock()
	ms, ok := a.sessions[id]
	a.mu.Unlock()
	if ok {
		return ms, nil
	}
	sess, err := a.store.Open(id)
	if err != nil {
		return nil, err
	}
	return a.attachSession(sess, nil)
}

func (a *Agent) makeEventSink(sessionID string) harness.EventSink {
	return func(ev harness.Event) {
		ctx := context.Background()
		switch ev.Kind {
		case harness.EventTextDelta:
			if ev.Delta != "" {
				a.sendUpdate(ctx, sessionID, schema.AgentMessageChunk{
					Content: schema.AnyContentBlock{Block: schema.TextContentBlock{Type: "text", Text: ev.Delta}},
				})
			}
		case harness.EventThoughtDelta:
			if ev.Delta != "" {
				a.sendUpdate(ctx, sessionID, schema.AgentThoughtChunk{
					Content: schema.AnyContentBlock{Block: schema.TextContentBlock{Type: "text", Text: ev.Delta}},
				})
			}
		case harness.EventToolStart:
			title := ev.Description
			if title == "" {
				title = ev.ToolName
			}
			a.sendUpdate(ctx, sessionID, schema.ToolCallUpdate{
				ToolCallID: ev.ToolCallID,
				Name:       ev.ToolName,
				Title:      title,
				Kind:       "execute",
				Status:     "in_progress",
				RawInput:   ev.ToolArgs,
			})
		case harness.EventToolOutput:
			if ev.Delta != "" {
				a.sendUpdate(ctx, sessionID, schema.ToolCallContentChunkUpdate{
					ToolCallID: ev.ToolCallID,
					Content: schema.AnyToolCallContent{
						Content: schema.ContentToolCallContent{
							Type:    "content",
							Content: schema.AnyContentBlock{Block: schema.TextContentBlock{Type: "text", Text: ev.Delta}},
						},
					},
				})
			}
		case harness.EventToolEnd:
			status := "completed"
			if !ev.OK {
				status = "failed"
			}
			a.sendUpdate(ctx, sessionID, schema.ToolCallUpdate{
				ToolCallID: ev.ToolCallID,
				Name:       ev.ToolName,
				Title:      ev.Description,
				Kind:       "execute",
				Status:     status,
				RawOutput: map[string]any{
					"exitCode":   ev.ExitCode,
					"durationMs": ev.Duration.Milliseconds(),
					"timedOut":   ev.TimedOut,
					"ok":         ev.OK,
				},
				Content: []schema.AnyToolCallContent{{
					Content: schema.ContentToolCallContent{
						Type:    "content",
						Content: schema.AnyContentBlock{Block: schema.TextContentBlock{Type: "text", Text: ev.Output}},
					},
				}},
			})
		}
	}
}

func (a *Agent) makePermissionCheck(sessionID string) harness.PermissionCheck {
	return func(ctx context.Context, toolCallID, _, _ string) (bool, error) {
		conn := a.connection()
		if conn == nil {
			return true, nil
		}
		resp, err := conn.RequestPermission(ctx, schema.RequestPermissionRequest{
			SessionID: sessionID,
			ToolCall: &schema.PermissionToolCallRef{
				ToolCallID: toolCallID,
			},
			Options: []schema.PermissionOption{
				{OptionID: "allow_once", Name: "Allow once", Kind: schema.PermissionOptionKindAllowOnce},
				{OptionID: "reject_once", Name: "Reject", Kind: schema.PermissionOptionKindRejectOnce},
			},
		})
		if err != nil {
			return false, err
		}
		if allowed, ok := resp.Outcome.Outcome.(schema.AllowedOutcome); ok {
			return strings.Contains(strings.ToLower(allowed.OptionID), "allow"), nil
		}
		return false, nil
	}
}

func (a *Agent) sendUpdate(ctx context.Context, sessionID string, update schema.SessionUpdate) {
	conn := a.connection()
	if conn == nil {
		return
	}
	_ = conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: sessionID,
		Update:    schema.AnySessionUpdate{Update: update},
	})
}

func (a *Agent) replayJournal(ctx context.Context, sess *session.Session) {
	entries, err := sess.ReadJournal()
	if err != nil {
		return
	}
	for _, e := range entries {
		text, _ := e.Fields["text"].(string)
		if text == "" {
			continue
		}
		block := schema.AnyContentBlock{Block: schema.TextContentBlock{Type: "text", Text: text}}
		switch e.Kind {
		case "user":
			a.sendUpdate(ctx, sess.ID, schema.UserMessageChunk{Content: block})
		case "assistant":
			a.sendUpdate(ctx, sess.ID, schema.AgentMessageChunk{Content: block})
		case "reasoning":
			a.sendUpdate(ctx, sess.ID, schema.AgentThoughtChunk{Content: block})
		}
	}
}

func (ms *managedSession) cancelActive() {
	ms.mu.Lock()
	cancel := ms.cancelFn
	ms.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func extractPromptText(blocks []schema.AnyContentBlock) string {
	var parts []string
	for _, b := range blocks {
		switch blk := b.Block.(type) {
		case schema.TextContentBlock:
			parts = append(parts, blk.Text)
		case *schema.TextContentBlock:
			if blk != nil {
				parts = append(parts, blk.Text)
			}
		case schema.ResourceLinkContentBlock:
			parts = append(parts, fmt.Sprintf("%s: %s", blk.Name, blk.URI))
		default:
			raw, _ := json.Marshal(b)
			parts = append(parts, string(raw))
		}
	}
	return strings.Join(parts, "\n\n")
}

func mapStopReason(r harness.StopReason) schema.StopReason {
	switch r {
	case harness.StopReasonCancelled:
		return schema.StopReasonCancelled
	case harness.StopReasonMaxTurns:
		return schema.StopReasonMaxTurnRequests
	case harness.StopReasonRefusal:
		return schema.StopReasonRefusal
	case harness.StopReasonContextFull:
		return schema.StopReasonMaxTokens
	default:
		return schema.StopReasonEndTurn
	}
}

func (a *Agent) availableModels(current string) []schema.ModelInfo {
	if len(a.models) > 0 {
		out := make([]schema.ModelInfo, len(a.models))
		copy(out, a.models)
		return out
	}
	return []schema.ModelInfo{
		{ID: current, ModelID: current, Name: current},
	}
}

func (a *Agent) sessionConfigOptions(cfg session.Config) []schema.ConfigOption {
	avail := a.availableModels(cfg.Model)
	modelChoices := make([]schema.SelectOption, 0, len(avail))
	for _, m := range avail {
		id := m.GetID()
		name := m.Name
		if name == "" {
			name = id
		}
		modelChoices = append(modelChoices, schema.SelectOption{Name: name, Value: id})
	}
	return []schema.ConfigOption{
		{
			Type:         "select",
			ID:           "model",
			Name:         "Model",
			Category:     "model",
			CurrentValue: cfg.Model,
			Options:      modelChoices,
		},
		{
			Type:         "select",
			ID:           "thought_level",
			Name:         "Reasoning Effort",
			Category:     "thought_level",
			CurrentValue: cfg.ReasoningEffort,
			Options: []schema.SelectOption{
				{Name: "Low", Value: "low"},
				{Name: "Medium", Value: "medium"},
				{Name: "High", Value: "high"},
			},
		},
	}
}

func filterSupportedMcpServers(list []schema.AnyMcpServer) []schema.AnyMcpServer {
	var out []schema.AnyMcpServer
	for _, s := range list {
		if s.ACP != nil || s.Stdio != nil {
			out = append(out, s)
		}
	}
	return out
}

func mcpServerNames(list []schema.AnyMcpServer) []string {
	names := make([]string, 0, len(list))
	for _, s := range list {
		switch {
		case s.Stdio != nil && s.Stdio.Name != "":
			names = append(names, s.Stdio.Name)
		case s.ACP != nil && s.ACP.Name != "":
			names = append(names, s.ACP.Name)
		}
	}
	return names
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
