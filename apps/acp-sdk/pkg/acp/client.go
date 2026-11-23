package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// Client defines the interface that an ACP v2 Client must implement.
type Client interface {
	RequestPermission(ctx context.Context, req schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error)
	SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error
	ConnectMcp(ctx context.Context, req schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error)
	McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error)
	NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error
	DisconnectMcp(ctx context.Context, req schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error)
	CreateElicitation(ctx context.Context, req schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error)
	CompleteElicitation(ctx context.Context, notif schema.CompleteElicitationNotification) error
	ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
	ExtNotification(ctx context.Context, method string, params json.RawMessage) error
}

// ClientConnector is an optional interface that a Client can implement to receive
// a reference to its ClientSideConnection when connected.
type ClientConnector interface {
	OnConnect(conn *ClientSideConnection)
}

// UnimplementedClient can be embedded by Client implementations to inherit default
// behavior for unimplemented methods (returning ErrMethodNotFound for requests
// and nil for notifications).
type UnimplementedClient struct{}

var _ Client = (*UnimplementedClient)(nil)

func (UnimplementedClient) RequestPermission(ctx context.Context, req schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	return nil
}
func (UnimplementedClient) ConnectMcp(ctx context.Context, req schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error {
	return nil
}
func (UnimplementedClient) DisconnectMcp(ctx context.Context, req schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) CreateElicitation(ctx context.Context, req schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) CompleteElicitation(ctx context.Context, notif schema.CompleteElicitationNotification) error {
	return nil
}
func (UnimplementedClient) ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error) {
	return nil, connection.ErrMethodNotFound
}
func (UnimplementedClient) ExtNotification(ctx context.Context, method string, params json.RawMessage) error {
	return nil
}

type updateSubscription struct {
	sessionID string
	mu        sync.Mutex
	queue     []schema.SessionUpdate
	signal    chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	out       chan schema.SessionUpdate
	wg        sync.WaitGroup
}

func newUpdateSubscription(sessionID string, connDone <-chan struct{}) *updateSubscription {
	sub := &updateSubscription{
		sessionID: sessionID,
		signal:    make(chan struct{}, 1),
		done:      make(chan struct{}),
		out:       make(chan schema.SessionUpdate),
	}
	sub.wg.Add(1)
	go sub.relayLoop(connDone)
	return sub
}

func (s *updateSubscription) enqueue(update schema.SessionUpdate) {
	if update == nil {
		return
	}
	s.mu.Lock()
	s.queue = append(s.queue, update)
	s.mu.Unlock()
	select {
	case s.signal <- struct{}{}:
	default:
	}
}

func (s *updateSubscription) relayLoop(connDone <-chan struct{}) {
	defer s.wg.Done()
	defer close(s.out)

	for {
		select {
		case <-s.done:
			return
		case <-connDone:
			return
		case <-s.signal:
			for {
				s.mu.Lock()
				if len(s.queue) == 0 {
					s.mu.Unlock()
					break
				}
				u := s.queue[0]
				s.queue[0] = nil
				s.queue = s.queue[1:]
				s.mu.Unlock()

				select {
				case s.out <- u:
				case <-s.done:
					return
				case <-connDone:
					return
				}
			}
		}
	}
}

func (s *updateSubscription) close() {
	s.closeOnce.Do(func() {
		close(s.done)
	})
	s.wg.Wait()
}

// ClientSideConnection wraps an underlying Connection to dispatch requests
// from an ACP Agent to a Client implementation, and provides methods for the
// Client to call the Agent across the wire.
type ClientSideConnection struct {
	conn      *connection.Connection
	client    Client
	initState *InitializationState
	router    *MethodRouter
	subsMu    sync.Mutex
	subs      map[*updateSubscription]struct{}
}

// NewClientSideConnection creates a new ClientSideConnection.
func NewClientSideConnection(client Client, tr transport.Transport, opts ...connection.ConnectionOption) *ClientSideConnection {
	initState := NewInitializationState()
	csc := &ClientSideConnection{
		client:    client,
		initState: initState,
		subs:      make(map[*updateSubscription]struct{}),
	}
	csc.router = newClientRouterWithHook(client, initState, csc.publishUpdate)

	csc.conn = connection.NewConnection(tr, csc.router.DispatchMethod, csc.router.DispatchNotification, opts...)

	if connector, ok := client.(ClientConnector); ok {
		connector.OnConnect(csc)
	}

	return csc
}

// SubscribeUpdates returns a receive-only channel of SessionUpdate events for the given sessionID
// (or all sessions if sessionID is empty) along with an unsubscribe function.
// Calling the unsubscribe function stops delivery and closes the returned channel.
func (c *ClientSideConnection) SubscribeUpdates(sessionID string) (<-chan schema.SessionUpdate, func()) {
	sub := newUpdateSubscription(sessionID, c.conn.Done())

	c.subsMu.Lock()
	c.subs[sub] = struct{}{}
	c.subsMu.Unlock()

	unsubscribe := func() {
		c.subsMu.Lock()
		delete(c.subs, sub)
		c.subsMu.Unlock()
		sub.close()
	}

	return sub.out, unsubscribe
}

func (c *ClientSideConnection) publishUpdate(notif schema.UpdateSessionNotification) {
	c.subsMu.Lock()
	subs := make([]*updateSubscription, 0, len(c.subs))
	for sub := range c.subs {
		if sub.sessionID == "" || sub.sessionID == notif.SessionID {
			subs = append(subs, sub)
		}
	}
	c.subsMu.Unlock()

	for _, sub := range subs {
		sub.enqueue(notif.Update.Update)
	}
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

// Agent Calls (Client calls Agent across the wire)

// SetAllowLegacyProtocol enables or disables accepting protocolVersion 1 in InitializeResponse
// for agents (like `agy acp`) that advertise protocolVersion 1 while supporting v2 session methods.
func (c *ClientSideConnection) SetAllowLegacyProtocol(allow bool) {
	c.initState.SetAllowLegacyProtocol(allow)
}

func (c *ClientSideConnection) Initialize(ctx context.Context, params schema.InitializeRequest) (*schema.InitializeResponse, error) {
	if err := c.initState.Begin(params); err != nil {
		return nil, err
	}
	raw, err := c.conn.SendRequest(ctx, MethodInitialize, params)
	if err != nil {
		c.initState.Fail(err)
		return nil, err
	}
	var resp schema.InitializeResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		c.initState.Fail(err)
		return nil, fmt.Errorf("unmarshal InitializeResponse: %w", err)
	}
	if resp.Info.Name == "" && resp.AgentInfo != nil {
		resp.Info = *resp.AgentInfo
	}
	if err := c.initState.Complete(resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Authenticate sends the "authenticate" JSON-RPC request (used by agents like Antigravity ACP)
// and falls back to "auth/login" if "authenticate" returns MethodNotFound.
func (c *ClientSideConnection) Authenticate(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error) {
	if err := c.initState.Require(ctx, MethodAuthenticate); err != nil {
		return nil, err
	}
	raw, err := c.conn.SendRequest(ctx, MethodAuthenticate, req)
	if err != nil {
		var reqErr *connection.RequestError
		if errors.As(err, &reqErr) && reqErr.Code == connection.CodeMethodNotFound {
			return c.Login(ctx, req)
		}
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.LoginAuthResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal LoginAuthResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodAuthLogin, req)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.LoginAuthResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal LoginAuthResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) Logout(ctx context.Context, req schema.LogoutAuthRequest) (*schema.LogoutAuthResponse, error) {
	raw, err := c.conn.SendRequest(ctx, MethodAuthLogout, req)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var resp schema.LogoutAuthResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal LogoutAuthResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) NewSession(ctx context.Context, params schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	if err := c.initState.Require(ctx, MethodSessionNew); err != nil {
		return nil, err
	}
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

// Prompt sends a prompt to the agent and returns the PromptResponse immediately
// once the agent accepts the prompt into the session. Streaming session updates
// are delivered independently via SessionUpdate and SubscribeUpdates.
func (c *ClientSideConnection) Prompt(ctx context.Context, params schema.PromptRequest) (*schema.PromptResponse, error) {
	if err := c.initState.Require(ctx, MethodSessionPrompt); err != nil {
		return nil, err
	}
	raw, err := c.conn.SendRequest(ctx, MethodSessionPrompt, params)
	if err != nil {
		return nil, err
	}

	var resp schema.PromptResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal PromptResponse: %w", err)
	}
	return &resp, nil
}

func (c *ClientSideConnection) CancelSession(ctx context.Context, notif schema.CancelSessionNotification) error {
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
	if !strings.HasPrefix(method, "_") {
		return nil, connection.NewInvalidParamsError("ACP extension methods must start with '_'")
	}
	if err := c.initState.Require(ctx, method); err != nil {
		return nil, err
	}
	return c.conn.SendRequest(ctx, method, params)
}

func (c *ClientSideConnection) ExtNotification(ctx context.Context, method string, params any) error {
	if !strings.HasPrefix(method, "_") {
		return connection.NewInvalidParamsError("ACP extension methods must start with '_'")
	}
	if err := c.initState.Require(ctx, method); err != nil {
		return err
	}
	return c.conn.SendNotification(ctx, method, params)
}
