package acp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// Agent defines the interface that an ACP Agent must implement.
type Agent interface {
	// Lifecycle & Core
	Initialize(ctx context.Context, params schema.InitializeRequest) (*schema.InitializeResponse, error)
	Authenticate(ctx context.Context, params schema.AuthenticateRequest) (*schema.AuthenticateResponse, error)
	Logout(ctx context.Context, params schema.LogoutRequest) (*schema.LogoutResponse, error)

	// Session Management
	NewSession(ctx context.Context, params schema.NewSessionRequest) (*schema.NewSessionResponse, error)
	LoadSession(ctx context.Context, params schema.LoadSessionRequest) (*schema.LoadSessionResponse, error)
	ListSessions(ctx context.Context, params schema.ListSessionsRequest) (*schema.ListSessionsResponse, error)
	SetSessionMode(ctx context.Context, params schema.SetSessionModeRequest) (*schema.SetSessionModeResponse, error)
	SetConfigOption(ctx context.Context, params schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error)
	Prompt(ctx context.Context, params schema.PromptRequest) (*schema.PromptResponse, error)
	Cancel(ctx context.Context, params schema.CancelNotification) error
	DeleteSession(ctx context.Context, params schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error)
	ForkSession(ctx context.Context, params schema.ForkSessionRequest) (*schema.ForkSessionResponse, error)
	ResumeSession(ctx context.Context, params schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error)
	CloseSession(ctx context.Context, params schema.CloseSessionRequest) (*schema.CloseSessionResponse, error)

	// Providers (LLM configuration)
	ListProviders(ctx context.Context, params schema.ListProvidersRequest) (*schema.ListProvidersResponse, error)
	SetProvider(ctx context.Context, params schema.SetProviderRequest) (*schema.SetProviderResponse, error)
	DisableProvider(ctx context.Context, params schema.DisableProviderRequest) (*schema.DisableProviderResponse, error)

	// Model Context Protocol (MCP)
	McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error)
	NotifyMcp(ctx context.Context, params schema.MessageMcpNotification) error

	// Next Edit Suggestions (NES)
	StartNes(ctx context.Context, params schema.StartNesRequest) (*schema.StartNesResponse, error)
	SuggestNes(ctx context.Context, params schema.SuggestNesRequest) (*schema.SuggestNesResponse, error)
	CloseNes(ctx context.Context, params schema.CloseNesRequest) (*schema.CloseNesResponse, error)
	AcceptNes(ctx context.Context, params schema.AcceptNesNotification) error
	RejectNes(ctx context.Context, params schema.RejectNesNotification) error

	// Documents
	DidOpen(ctx context.Context, params schema.DidOpenDocumentNotification) error
	DidChange(ctx context.Context, params schema.DidChangeDocumentNotification) error
	DidClose(ctx context.Context, params schema.DidCloseDocumentNotification) error
	DidSave(ctx context.Context, params schema.DidSaveDocumentNotification) error
	DidFocus(ctx context.Context, params schema.DidFocusDocumentNotification) error

	// Protocol Extensions
	ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
	ExtNotification(ctx context.Context, method string, params json.RawMessage) error
}

// AgentConnector is an optional interface that an Agent can implement to receive
// a reference to its AgentSideConnection when connected.
type AgentConnector interface {
	OnConnect(conn *AgentSideConnection)
}

// UnimplementedAgent can be embedded by Agent implementations to inherit default
// no-op behavior for unimplemented methods.
type UnimplementedAgent struct{}

func (UnimplementedAgent) Initialize(ctx context.Context, params schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Authenticate(ctx context.Context, params schema.AuthenticateRequest) (*schema.AuthenticateResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Logout(ctx context.Context, params schema.LogoutRequest) (*schema.LogoutResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) NewSession(ctx context.Context, params schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) LoadSession(ctx context.Context, params schema.LoadSessionRequest) (*schema.LoadSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ListSessions(ctx context.Context, params schema.ListSessionsRequest) (*schema.ListSessionsResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SetSessionMode(ctx context.Context, params schema.SetSessionModeRequest) (*schema.SetSessionModeResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SetConfigOption(ctx context.Context, params schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Prompt(ctx context.Context, params schema.PromptRequest) (*schema.PromptResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Cancel(ctx context.Context, params schema.CancelNotification) error {
	return nil
}
func (UnimplementedAgent) DeleteSession(ctx context.Context, params schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ForkSession(ctx context.Context, params schema.ForkSessionRequest) (*schema.ForkSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ResumeSession(ctx context.Context, params schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) CloseSession(ctx context.Context, params schema.CloseSessionRequest) (*schema.CloseSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ListProviders(ctx context.Context, params schema.ListProvidersRequest) (*schema.ListProvidersResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SetProvider(ctx context.Context, params schema.SetProviderRequest) (*schema.SetProviderResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) DisableProvider(ctx context.Context, params schema.DisableProviderRequest) (*schema.DisableProviderResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) NotifyMcp(ctx context.Context, params schema.MessageMcpNotification) error {
	return nil
}
func (UnimplementedAgent) StartNes(ctx context.Context, params schema.StartNesRequest) (*schema.StartNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SuggestNes(ctx context.Context, params schema.SuggestNesRequest) (*schema.SuggestNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) CloseNes(ctx context.Context, params schema.CloseNesRequest) (*schema.CloseNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) AcceptNes(ctx context.Context, params schema.AcceptNesNotification) error {
	return nil
}
func (UnimplementedAgent) RejectNes(ctx context.Context, params schema.RejectNesNotification) error {
	return nil
}
func (UnimplementedAgent) DidOpen(ctx context.Context, params schema.DidOpenDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidChange(ctx context.Context, params schema.DidChangeDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidClose(ctx context.Context, params schema.DidCloseDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidSave(ctx context.Context, params schema.DidSaveDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidFocus(ctx context.Context, params schema.DidFocusDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ExtNotification(ctx context.Context, method string, params json.RawMessage) error {
	return nil
}

// AgentSideConnection wraps an underlying Connection to dispatch requests
// from an ACP Client to an Agent implementation, and provides methods for the
// Agent to call back into the Client.
type AgentSideConnection struct {
	conn  *connection.Connection
	agent Agent
}

// NewAgentSideConnection creates a new AgentSideConnection.
func NewAgentSideConnection(agent Agent, tr transport.Transport, opts ...connection.ConnectionOption) *AgentSideConnection {
	asc := &AgentSideConnection{
		agent: agent,
	}

	methodHandler := func(ctx context.Context, method string, rawParams json.RawMessage) (any, error) {
		return asc.dispatchMethod(ctx, method, rawParams)
	}

	notifHandler := func(ctx context.Context, method string, rawParams json.RawMessage) error {
		return asc.dispatchNotification(ctx, method, rawParams)
	}

	asc.conn = connection.NewConnection(tr, methodHandler, notifHandler, opts...)

	if connector, ok := agent.(AgentConnector); ok {
		connector.OnConnect(asc)
	}

	return asc
}

// Connection returns the underlying connection.Connection.
func (a *AgentSideConnection) Connection() *connection.Connection {
	return a.conn
}

// Close closes the underlying connection.
func (a *AgentSideConnection) Close() error {
	return a.conn.Close()
}

// Done returns a channel that is closed when the connection terminates.
func (a *AgentSideConnection) Done() <-chan struct{} {
	return a.conn.Done()
}

func (a *AgentSideConnection) dispatchMethod(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	switch method {
	case MethodInitialize:
		var p schema.InitializeRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.Initialize(ctx, p)

	case MethodAuthenticate:
		var p schema.AuthenticateRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.Authenticate(ctx, p)

	case MethodLogout:
		var p schema.LogoutRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.Logout(ctx, p)

	case MethodSessionNew:
		var p schema.NewSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.NewSession(ctx, p)

	case MethodSessionLoad:
		var p schema.LoadSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.LoadSession(ctx, p)

	case MethodSessionList:
		var p schema.ListSessionsRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.ListSessions(ctx, p)

	case MethodSessionSetMode:
		var p schema.SetSessionModeRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.SetSessionMode(ctx, p)

	case MethodSessionSetConfigOption:
		var p schema.SetSessionConfigOptionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.SetConfigOption(ctx, p)

	case MethodSessionPrompt:
		var p schema.PromptRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.Prompt(ctx, p)

	case MethodSessionDelete:
		var p schema.DeleteSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.DeleteSession(ctx, p)

	case MethodSessionFork:
		var p schema.ForkSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.ForkSession(ctx, p)

	case MethodSessionResume:
		var p schema.ResumeSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.ResumeSession(ctx, p)

	case MethodSessionClose:
		var p schema.CloseSessionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.CloseSession(ctx, p)

	case MethodProvidersList:
		var p schema.ListProvidersRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.ListProviders(ctx, p)

	case MethodProvidersSet:
		var p schema.SetProviderRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.SetProvider(ctx, p)

	case MethodProvidersDisable:
		var p schema.DisableProviderRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.DisableProvider(ctx, p)

	case MethodMcpMessage:
		var p schema.MessageMcpRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.McpMessage(ctx, p)

	case MethodNesStart:
		var p schema.StartNesRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.StartNes(ctx, p)

	case MethodNesSuggest:
		var p schema.SuggestNesRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.SuggestNes(ctx, p)

	case MethodNesClose:
		var p schema.CloseNesRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return a.agent.CloseNes(ctx, p)

	default:
		return a.agent.ExtMethod(ctx, method, raw)
	}
}

func (a *AgentSideConnection) dispatchNotification(ctx context.Context, method string, raw json.RawMessage) error {
	switch method {
	case MethodSessionCancel:
		var p schema.CancelNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.Cancel(ctx, p)

	case MethodMcpMessage:
		var p schema.MessageMcpNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.NotifyMcp(ctx, p)

	case MethodNesAccept:
		var p schema.AcceptNesNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.AcceptNes(ctx, p)

	case MethodNesReject:
		var p schema.RejectNesNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.RejectNes(ctx, p)

	case MethodDocumentDidOpen:
		var p schema.DidOpenDocumentNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.DidOpen(ctx, p)

	case MethodDocumentDidChange:
		var p schema.DidChangeDocumentNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.DidChange(ctx, p)

	case MethodDocumentDidClose:
		var p schema.DidCloseDocumentNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.DidClose(ctx, p)

	case MethodDocumentDidSave:
		var p schema.DidSaveDocumentNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.DidSave(ctx, p)

	case MethodDocumentDidFocus:
		var p schema.DidFocusDocumentNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return a.agent.DidFocus(ctx, p)

	default:
		return a.agent.ExtNotification(ctx, method, raw)
	}
}

// Client Calls (Agent calls Client across the wire)

func (a *AgentSideConnection) RequestPermission(ctx context.Context, params schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodSessionRequestPermission, params)
	if err != nil {
		return nil, err
	}
	var resp schema.RequestPermissionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal RequestPermissionResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) SessionUpdate(ctx context.Context, notif schema.SessionNotification) error {
	return a.conn.SendNotification(ctx, MethodSessionUpdate, notif)
}

func (a *AgentSideConnection) WriteTextFile(ctx context.Context, params schema.WriteTextFileRequest) (*schema.WriteTextFileResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodFsWriteTextFile, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.WriteTextFileResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal WriteTextFileResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) ReadTextFile(ctx context.Context, params schema.ReadTextFileRequest) (*schema.ReadTextFileResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodFsReadTextFile, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ReadTextFileResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ReadTextFileResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) CreateTerminal(ctx context.Context, params schema.CreateTerminalRequest) (*schema.CreateTerminalResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodTerminalCreate, params)
	if err != nil {
		return nil, err
	}
	var resp schema.CreateTerminalResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal CreateTerminalResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) TerminalOutput(ctx context.Context, params schema.TerminalOutputRequest) (*schema.TerminalOutputResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodTerminalOutput, params)
	if err != nil {
		return nil, err
	}
	var resp schema.TerminalOutputResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal TerminalOutputResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) ReleaseTerminal(ctx context.Context, params schema.ReleaseTerminalRequest) (*schema.ReleaseTerminalResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodTerminalRelease, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.ReleaseTerminalResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ReleaseTerminalResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) WaitForTerminalExit(ctx context.Context, params schema.WaitForTerminalExitRequest) (*schema.WaitForTerminalExitResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodTerminalWaitForExit, params)
	if err != nil {
		return nil, err
	}
	var resp schema.WaitForTerminalExitResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal WaitForTerminalExitResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) KillTerminal(ctx context.Context, params schema.KillTerminalRequest) (*schema.KillTerminalResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodTerminalKill, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.KillTerminalResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal KillTerminalResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) ConnectMcp(ctx context.Context, params schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodMcpConnect, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ConnectMcpResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ConnectMcpResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) DisconnectMcp(ctx context.Context, params schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodMcpDisconnect, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.DisconnectMcpResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal DisconnectMcpResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error) {
	raw, err := a.conn.SendRequest(ctx, MethodMcpMessage, params)
	if err != nil {
		return nil, err
	}
	var resp any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &resp)
	}
	return resp, nil
}

func (a *AgentSideConnection) NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error {
	return a.conn.SendNotification(ctx, MethodMcpMessage, notif)
}

func (a *AgentSideConnection) CreateElicitation(ctx context.Context, params schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error) {
	raw, err := a.conn.SendRequest(ctx, MethodElicitationCreate, params)
	if err != nil {
		return nil, err
	}
	var resp schema.CreateElicitationResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal CreateElicitationResponse: %w", err)
	}
	return &resp, nil
}

func (a *AgentSideConnection) CompleteElicitation(ctx context.Context, notif schema.CompleteElicitationNotification) error {
	return a.conn.SendNotification(ctx, MethodElicitationComplete, notif)
}

func (a *AgentSideConnection) ExtMethod(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return a.conn.SendRequest(ctx, method, params)
}

func (a *AgentSideConnection) ExtNotification(ctx context.Context, method string, params any) error {
	return a.conn.SendNotification(ctx, method, params)
}

func decodeParams(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return connection.NewInvalidParamsError(fmt.Sprintf("invalid parameters: %v", err))
	}
	return nil
}
