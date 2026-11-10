package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// Agent defines the interface that an ACP v2 Agent must implement.
type Agent interface {
	Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error)
	Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error)
	Logout(ctx context.Context, req schema.LogoutAuthRequest) (*schema.LogoutAuthResponse, error)
	ListProviders(ctx context.Context, req schema.ListProvidersRequest) (*schema.ListProvidersResponse, error)
	SetProvider(ctx context.Context, req schema.SetProviderRequest) (*schema.SetProviderResponse, error)
	DisableProvider(ctx context.Context, req schema.DisableProviderRequest) (*schema.DisableProviderResponse, error)
	NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error)
	ListSessions(ctx context.Context, req schema.ListSessionsRequest) (*schema.ListSessionsResponse, error)
	DeleteSession(ctx context.Context, req schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error)
	ForkSession(ctx context.Context, req schema.ForkSessionRequest) (*schema.ForkSessionResponse, error)
	ResumeSession(ctx context.Context, req schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error)
	CloseSession(ctx context.Context, req schema.CloseSessionRequest) (*schema.CloseSessionResponse, error)
	SetConfigOption(ctx context.Context, req schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error)
	Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error)
	CancelSession(ctx context.Context, notif schema.CancelSessionNotification) error
	McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error)
	NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error
	StartNes(ctx context.Context, req schema.StartNesRequest) (*schema.StartNesResponse, error)
	SuggestNes(ctx context.Context, req schema.SuggestNesRequest) (*schema.SuggestNesResponse, error)
	AcceptNes(ctx context.Context, notif schema.AcceptNesNotification) error
	RejectNes(ctx context.Context, notif schema.RejectNesNotification) error
	CloseNes(ctx context.Context, req schema.CloseNesRequest) (*schema.CloseNesResponse, error)
	DidOpen(ctx context.Context, notif schema.DidOpenDocumentNotification) error
	DidChange(ctx context.Context, notif schema.DidChangeDocumentNotification) error
	DidClose(ctx context.Context, notif schema.DidCloseDocumentNotification) error
	DidSave(ctx context.Context, notif schema.DidSaveDocumentNotification) error
	DidFocus(ctx context.Context, notif schema.DidFocusDocumentNotification) error
	ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
	ExtNotification(ctx context.Context, method string, params json.RawMessage) error
}

// AgentConnector is an optional interface that an Agent can implement to receive
// a reference to its AgentSideConnection when connected.
type AgentConnector interface {
	OnConnect(conn *AgentSideConnection)
}

// UnimplementedAgent can be embedded by Agent implementations to inherit default
// behavior for unimplemented methods (returning ErrMethodNotFound for requests
// and nil for notifications).
type UnimplementedAgent struct{}

var _ Agent = (*UnimplementedAgent)(nil)

func (UnimplementedAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Logout(ctx context.Context, req schema.LogoutAuthRequest) (*schema.LogoutAuthResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ListProviders(ctx context.Context, req schema.ListProvidersRequest) (*schema.ListProvidersResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SetProvider(ctx context.Context, req schema.SetProviderRequest) (*schema.SetProviderResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) DisableProvider(ctx context.Context, req schema.DisableProviderRequest) (*schema.DisableProviderResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ListSessions(ctx context.Context, req schema.ListSessionsRequest) (*schema.ListSessionsResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) DeleteSession(ctx context.Context, req schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ForkSession(ctx context.Context, req schema.ForkSessionRequest) (*schema.ForkSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) ResumeSession(ctx context.Context, req schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) CloseSession(ctx context.Context, req schema.CloseSessionRequest) (*schema.CloseSessionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SetConfigOption(ctx context.Context, req schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) CancelSession(ctx context.Context, notif schema.CancelSessionNotification) error {
	return nil
}
func (UnimplementedAgent) McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error {
	return nil
}
func (UnimplementedAgent) StartNes(ctx context.Context, req schema.StartNesRequest) (*schema.StartNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) SuggestNes(ctx context.Context, req schema.SuggestNesRequest) (*schema.SuggestNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) AcceptNes(ctx context.Context, notif schema.AcceptNesNotification) error {
	return nil
}
func (UnimplementedAgent) RejectNes(ctx context.Context, notif schema.RejectNesNotification) error {
	return nil
}
func (UnimplementedAgent) CloseNes(ctx context.Context, req schema.CloseNesRequest) (*schema.CloseNesResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedAgent) DidOpen(ctx context.Context, notif schema.DidOpenDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidChange(ctx context.Context, notif schema.DidChangeDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidClose(ctx context.Context, notif schema.DidCloseDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidSave(ctx context.Context, notif schema.DidSaveDocumentNotification) error {
	return nil
}
func (UnimplementedAgent) DidFocus(ctx context.Context, notif schema.DidFocusDocumentNotification) error {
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
	conn      *connection.Connection
	agent     Agent
	initState *InitializationState
	router    *MethodRouter
}

// NewAgentSideConnection creates a new AgentSideConnection.
func NewAgentSideConnection(agent Agent, tr transport.Transport, opts ...connection.ConnectionOption) *AgentSideConnection {
	initState := NewInitializationState()
	router := NewAgentRouter(agent, initState)
	asc := &AgentSideConnection{
		agent:     agent,
		initState: initState,
		router:    router,
	}

	asc.conn = connection.NewConnection(tr, router.DispatchMethod, router.DispatchNotification, opts...)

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

func (a *AgentSideConnection) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	return a.conn.SendNotification(ctx, MethodSessionUpdate, notif)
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
	if !strings.HasPrefix(method, "_") {
		return nil, connection.NewInvalidParamsError("ACP extension methods must start with '_'")
	}
	if err := a.initState.Require(ctx, method); err != nil {
		return nil, err
	}
	return a.conn.SendRequest(ctx, method, params)
}

func (a *AgentSideConnection) ExtNotification(ctx context.Context, method string, params any) error {
	if !strings.HasPrefix(method, "_") {
		return connection.NewInvalidParamsError("ACP extension methods must start with '_'")
	}
	if err := a.initState.Require(ctx, method); err != nil {
		return err
	}
	return a.conn.SendNotification(ctx, method, params)
}
