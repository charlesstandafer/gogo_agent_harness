package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// Client defines the interface that an ACP Client must implement.
type Client interface {
	RequestPermission(ctx context.Context, params schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error)
	SessionUpdate(ctx context.Context, params schema.SessionNotification) error
	WriteTextFile(ctx context.Context, params schema.WriteTextFileRequest) (*schema.WriteTextFileResponse, error)
	ReadTextFile(ctx context.Context, params schema.ReadTextFileRequest) (*schema.ReadTextFileResponse, error)

	// Terminal
	CreateTerminal(ctx context.Context, params schema.CreateTerminalRequest) (*schema.CreateTerminalResponse, error)
	TerminalOutput(ctx context.Context, params schema.TerminalOutputRequest) (*schema.TerminalOutputResponse, error)
	ReleaseTerminal(ctx context.Context, params schema.ReleaseTerminalRequest) (*schema.ReleaseTerminalResponse, error)
	WaitForTerminalExit(ctx context.Context, params schema.WaitForTerminalExitRequest) (*schema.WaitForTerminalExitResponse, error)
	KillTerminal(ctx context.Context, params schema.KillTerminalRequest) (*schema.KillTerminalResponse, error)

	// MCP
	ConnectMcp(ctx context.Context, params schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error)
	DisconnectMcp(ctx context.Context, params schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error)
	McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error)
	NotifyMcp(ctx context.Context, params schema.MessageMcpNotification) error

	// Elicitation
	CreateElicitation(ctx context.Context, params schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error)
	CompleteElicitation(ctx context.Context, params schema.CompleteElicitationNotification) error

	// Protocol Extensions
	ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
	ExtNotification(ctx context.Context, method string, params json.RawMessage) error
}

// ClientConnector is an optional interface that a Client can implement to receive
// a reference to its ClientSideConnection when connected.
type ClientConnector interface {
	OnConnect(conn *ClientSideConnection)
}

// UnimplementedClient can be embedded by Client implementations to inherit default
// behavior for unimplemented methods.
type UnimplementedClient struct{}

func (UnimplementedClient) RequestPermission(ctx context.Context, params schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) SessionUpdate(ctx context.Context, params schema.SessionNotification) error {
	return nil
}
func (UnimplementedClient) WriteTextFile(ctx context.Context, params schema.WriteTextFileRequest) (*schema.WriteTextFileResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) ReadTextFile(ctx context.Context, params schema.ReadTextFileRequest) (*schema.ReadTextFileResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) CreateTerminal(ctx context.Context, params schema.CreateTerminalRequest) (*schema.CreateTerminalResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) TerminalOutput(ctx context.Context, params schema.TerminalOutputRequest) (*schema.TerminalOutputResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) ReleaseTerminal(ctx context.Context, params schema.ReleaseTerminalRequest) (*schema.ReleaseTerminalResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) WaitForTerminalExit(ctx context.Context, params schema.WaitForTerminalExitRequest) (*schema.WaitForTerminalExitResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) KillTerminal(ctx context.Context, params schema.KillTerminalRequest) (*schema.KillTerminalResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) ConnectMcp(ctx context.Context, params schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) DisconnectMcp(ctx context.Context, params schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) NotifyMcp(ctx context.Context, params schema.MessageMcpNotification) error {
	return nil
}
func (UnimplementedClient) CreateElicitation(ctx context.Context, params schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) CompleteElicitation(ctx context.Context, params schema.CompleteElicitationNotification) error {
	return nil
}
func (UnimplementedClient) ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) ExtNotification(ctx context.Context, method string, params json.RawMessage) error {
	return nil
}

type sessionUpdateTracker struct {
	mu      sync.Mutex
	pending map[string]map[chan struct{}]struct{}
}

func newSessionUpdateTracker() *sessionUpdateTracker {
	return &sessionUpdateTracker{
		pending: make(map[string]map[chan struct{}]struct{}),
	}
}

func (s *sessionUpdateTracker) register(sessionID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	done := make(chan struct{})
	set, exists := s.pending[sessionID]
	if !exists {
		set = make(map[chan struct{}]struct{})
		s.pending[sessionID] = set
	}
	set[done] = struct{}{}
	return done
}

func (s *sessionUpdateTracker) unregister(sessionID string, done chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if set, exists := s.pending[sessionID]; exists {
		delete(set, done)
		if len(set) == 0 {
			delete(s.pending, sessionID)
		}
	}
}

func (s *sessionUpdateTracker) wait(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	set, exists := s.pending[sessionID]
	if !exists || len(set) == 0 {
		s.mu.Unlock()
		return nil
	}
	chans := make([]chan struct{}, 0, len(set))
	for ch := range set {
		chans = append(chans, ch)
	}
	s.mu.Unlock()

	for _, ch := range chans {
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// ClientSideConnection wraps an underlying Connection to dispatch requests
// from an ACP Agent to a Client implementation, and provides methods for the
// Client to call the Agent across the wire.
type ClientSideConnection struct {
	conn           *connection.Connection
	client         Client
	sessionUpdates *sessionUpdateTracker
}

// NewClientSideConnection creates a new ClientSideConnection.
func NewClientSideConnection(client Client, tr transport.Transport, opts ...connection.ConnectionOption) *ClientSideConnection {
	csc := &ClientSideConnection{
		client:         client,
		sessionUpdates: newSessionUpdateTracker(),
	}

	methodHandler := func(ctx context.Context, method string, rawParams json.RawMessage) (any, error) {
		return csc.dispatchMethod(ctx, method, rawParams)
	}

	notifHandler := func(ctx context.Context, method string, rawParams json.RawMessage) error {
		return csc.dispatchNotification(ctx, method, rawParams)
	}

	csc.conn = connection.NewConnection(tr, methodHandler, notifHandler, opts...)

	if connector, ok := client.(ClientConnector); ok {
		connector.OnConnect(csc)
	}

	return csc
}

// Connection returns the underlying connection.Connection.
func (c *ClientSideConnection) Connection() *connection.Connection {
	return c.conn
}

// Close closes the underlying connection.
func (c *ClientSideConnection) Close() error {
	return c.conn.Close()
}

// Done returns a channel that is closed when the connection terminates.
func (c *ClientSideConnection) Done() <-chan struct{} {
	return c.conn.Done()
}

func (c *ClientSideConnection) dispatchMethod(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	switch method {
	case MethodSessionRequestPermission:
		var p schema.RequestPermissionRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.RequestPermission(ctx, p)

	case MethodFsWriteTextFile:
		var p schema.WriteTextFileRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.WriteTextFile(ctx, p)

	case MethodFsReadTextFile:
		var p schema.ReadTextFileRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.ReadTextFile(ctx, p)

	case MethodTerminalCreate:
		var p schema.CreateTerminalRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.CreateTerminal(ctx, p)

	case MethodTerminalOutput:
		var p schema.TerminalOutputRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.TerminalOutput(ctx, p)

	case MethodTerminalRelease:
		var p schema.ReleaseTerminalRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.ReleaseTerminal(ctx, p)

	case MethodTerminalWaitForExit:
		var p schema.WaitForTerminalExitRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.WaitForTerminalExit(ctx, p)

	case MethodTerminalKill:
		var p schema.KillTerminalRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.KillTerminal(ctx, p)

	case MethodMcpConnect:
		var p schema.ConnectMcpRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.ConnectMcp(ctx, p)

	case MethodMcpDisconnect:
		var p schema.DisconnectMcpRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.DisconnectMcp(ctx, p)

	case MethodMcpMessage:
		var p schema.MessageMcpRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.McpMessage(ctx, p)

	case MethodElicitationCreate:
		var p schema.CreateElicitationRequest
		if err := decodeParams(raw, &p); err != nil {
			return nil, err
		}
		return c.client.CreateElicitation(ctx, p)

	default:
		return c.client.ExtMethod(ctx, method, raw)
	}
}

func (c *ClientSideConnection) dispatchNotification(ctx context.Context, method string, raw json.RawMessage) error {
	switch method {
	case MethodSessionUpdate:
		var p schema.SessionNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		done := c.sessionUpdates.register(p.SessionID)
		defer func() {
			close(done)
			c.sessionUpdates.unregister(p.SessionID, done)
		}()
		return c.client.SessionUpdate(ctx, p)

	case MethodMcpMessage:
		var p schema.MessageMcpNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return c.client.NotifyMcp(ctx, p)

	case MethodElicitationComplete:
		var p schema.CompleteElicitationNotification
		if err := decodeParams(raw, &p); err != nil {
			return err
		}
		return c.client.CompleteElicitation(ctx, p)

	default:
		return c.client.ExtNotification(ctx, method, raw)
	}
}

// Agent Calls (Client calls Agent across the wire)

func (c *ClientSideConnection) Initialize(ctx context.Context, params schema.InitializeRequest) (*schema.InitializeResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodInitialize, params)
	if err != nil {
		return nil, err
	}
	var resp schema.InitializeResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal InitializeResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) Authenticate(ctx context.Context, params schema.AuthenticateRequest) (*schema.AuthenticateResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodAuthenticate, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.AuthenticateResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal AuthenticateResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) Logout(ctx context.Context, params schema.LogoutRequest) (*schema.LogoutResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodLogout, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.LogoutResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal LogoutResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) NewSession(ctx context.Context, params schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionNew, params)
	if err != nil {
		return nil, err
	}
	var resp schema.NewSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal NewSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) LoadSession(ctx context.Context, params schema.LoadSessionRequest) (*schema.LoadSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionLoad, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.LoadSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal LoadSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) ListSessions(ctx context.Context, params schema.ListSessionsRequest) (*schema.ListSessionsResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionList, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ListSessionsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ListSessionsResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) SetSessionMode(ctx context.Context, params schema.SetSessionModeRequest) (*schema.SetSessionModeResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionSetMode, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.SetSessionModeResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal SetSessionModeResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) SetConfigOption(ctx context.Context, params schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionSetConfigOption, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.SetSessionConfigOptionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal SetSessionConfigOptionResponse: %w", err)
	}
	return &resp, nil
}

// Prompt sends a prompt to the agent and waits for all associated background session
// update notifications to finish processing before returning.
func (c *ClientSideConnection) Prompt(ctx context.Context, params schema.PromptRequest) (*schema.PromptResponse, error) {
	raw, reqErr := c.conn.SendRequest(ctx, MethodSessionPrompt, params)
	waitErr := c.sessionUpdates.wait(ctx, params.SessionID)

	if reqErr != nil {
		return nil, reqErr
	}
	if waitErr != nil {
		return nil, waitErr
	}

	var resp schema.PromptResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal PromptResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) Cancel(ctx context.Context, notif schema.CancelNotification) error {
	return c.conn.SendNotification(ctx, MethodSessionCancel, notif)
}

func (c *ClientSideConnection) DeleteSession(ctx context.Context, params schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionDelete, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.DeleteSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal DeleteSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) ForkSession(ctx context.Context, params schema.ForkSessionRequest) (*schema.ForkSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionFork, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ForkSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ForkSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) ResumeSession(ctx context.Context, params schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionResume, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ResumeSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ResumeSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) CloseSession(ctx context.Context, params schema.CloseSessionRequest) (*schema.CloseSessionResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodSessionClose, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.CloseSessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal CloseSessionResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) ListProviders(ctx context.Context, params schema.ListProvidersRequest) (*schema.ListProvidersResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodProvidersList, params)
	if err != nil {
		return nil, err
	}
	var resp schema.ListProvidersResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal ListProvidersResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) SetProvider(ctx context.Context, params schema.SetProviderRequest) (*schema.SetProviderResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodProvidersSet, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.SetProviderResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal SetProviderResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) DisableProvider(ctx context.Context, params schema.DisableProviderRequest) (*schema.DisableProviderResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodProvidersDisable, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.DisableProviderResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal DisableProviderResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) McpMessage(ctx context.Context, params schema.MessageMcpRequest) (any, error) {
	raw, err := c.conn.SendRequest(ctx, MethodMcpMessage, params)
	if err != nil {
		return nil, err
	}
	var resp any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &resp)
	}
	return resp, nil
}

func (c *ClientSideConnection) NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error {
	return c.conn.SendNotification(ctx, MethodMcpMessage, notif)
}

func (c *ClientSideConnection) StartNes(ctx context.Context, params schema.StartNesRequest) (*schema.StartNesResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodNesStart, params)
	if err != nil {
		return nil, err
	}
	var resp schema.StartNesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal StartNesResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) SuggestNes(ctx context.Context, params schema.SuggestNesRequest) (*schema.SuggestNesResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodNesSuggest, params)
	if err != nil {
		return nil, err
	}
	var resp schema.SuggestNesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal SuggestNesResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) CloseNes(ctx context.Context, params schema.CloseNesRequest) (*schema.CloseNesResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodNesClose, params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.CloseNesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal CloseNesResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) AcceptNes(ctx context.Context, notif schema.AcceptNesNotification) error {
	return c.conn.SendNotification(ctx, MethodNesAccept, notif)
}

func (c *ClientSideConnection) RejectNes(ctx context.Context, notif schema.RejectNesNotification) error {
	return c.conn.SendNotification(ctx, MethodNesReject, notif)
}

func (c *ClientSideConnection) DidOpen(ctx context.Context, notif schema.DidOpenDocumentNotification) error {
	return c.conn.SendNotification(ctx, MethodDocumentDidOpen, notif)
}

func (c *ClientSideConnection) DidChange(ctx context.Context, notif schema.DidChangeDocumentNotification) error {
	return c.conn.SendNotification(ctx, MethodDocumentDidChange, notif)
}

func (c *ClientSideConnection) DidClose(ctx context.Context, notif schema.DidCloseDocumentNotification) error {
	return c.conn.SendNotification(ctx, MethodDocumentDidClose, notif)
}

func (c *ClientSideConnection) DidSave(ctx context.Context, notif schema.DidSaveDocumentNotification) error {
	return c.conn.SendNotification(ctx, MethodDocumentDidSave, notif)
}

func (c *ClientSideConnection) DidFocus(ctx context.Context, notif schema.DidFocusDocumentNotification) error {
	return c.conn.SendNotification(ctx, MethodDocumentDidFocus, notif)
}

func (c *ClientSideConnection) ExtMethod(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return c.conn.SendRequest(ctx, method, params)
}

func (c *ClientSideConnection) ExtNotification(ctx context.Context, method string, params any) error {
	return c.conn.SendNotification(ctx, method, params)
}
