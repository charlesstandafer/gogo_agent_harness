package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

// MethodRouter dispatches incoming ACP v2 JSON-RPC requests and notifications.
// It enforces initialization state gating before executing any handler and
// routes underscore-prefixed extension calls to ExtMethod / ExtNotification.
type MethodRouter struct {
	initState       *InitializationState
	initHandler     func(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error)
	methods         map[string]connection.MethodHandler
	notifications   map[string]connection.NotificationHandler
	extMethod       func(ctx context.Context, method string, params json.RawMessage) (any, error)
	extNotification func(ctx context.Context, method string, params json.RawMessage) error
}

// NewMethodRouter creates an empty MethodRouter bound to the given InitializationState.
func NewMethodRouter(initState *InitializationState) *MethodRouter {
	if initState == nil {
		initState = NewInitializationState()
	}
	return &MethodRouter{
		initState:     initState,
		methods:       make(map[string]connection.MethodHandler),
		notifications: make(map[string]connection.NotificationHandler),
	}
}

// RegisterInitialize registers the handshake handler for the "initialize" method.
func (r *MethodRouter) RegisterInitialize(handler func(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error)) {
	r.initHandler = handler
}

// RegisterMethod registers a JSON-RPC request handler for a specific method name.
func (r *MethodRouter) RegisterMethod(method string, handler connection.MethodHandler) {
	r.methods[method] = handler
}

// RegisterNotification registers a JSON-RPC notification handler for a specific method name.
func (r *MethodRouter) RegisterNotification(method string, handler connection.NotificationHandler) {
	r.notifications[method] = handler
}

// SetExtensionHandlers configures the fallback handlers for extension methods and notifications
// (those prefixed with "_").
func (r *MethodRouter) SetExtensionHandlers(
	extMethod func(ctx context.Context, method string, params json.RawMessage) (any, error),
	extNotification func(ctx context.Context, method string, params json.RawMessage) error,
) {
	r.extMethod = extMethod
	r.extNotification = extNotification
}

// DispatchMethod routes an incoming JSON-RPC request.
//   - For "initialize" (when registered), it transitions InitializationState through Begin -> Complete/Fail.
//   - For all other methods, it requires InitializationState to be initialized first.
//   - Unrecognized methods starting with "_" are routed to ExtMethod; all other unknown methods return -32601.
func (r *MethodRouter) DispatchMethod(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	if method == MethodInitialize && r.initHandler != nil {
		var req schema.InitializeRequest
		if err := decodeParams(raw, &req); err != nil {
			r.initState.Fail(err)
			return nil, err
		}
		if err := r.initState.Begin(req); err != nil {
			r.initState.Fail(err)
			return nil, err
		}
		resp, err := r.initHandler(ctx, req)
		if err != nil {
			normErr := normalizeMethodError(method, err)
			r.initState.Fail(normErr)
			return nil, normErr
		}
		if resp == nil {
			nilErr := connection.NewInvalidRequestError(map[string]string{
				"details": "ACP v2 initialize handler returned nil response",
			})
			r.initState.Fail(nilErr)
			return nil, nilErr
		}
		if err := r.initState.Complete(*resp); err != nil {
			r.initState.Fail(err)
			return nil, err
		}
		return resp, nil
	}

	if err := r.initState.Require(ctx, method); err != nil {
		return nil, err
	}

	if handler, ok := r.methods[method]; ok {
		res, err := handler(ctx, method, raw)
		if err != nil {
			return nil, normalizeMethodError(method, err)
		}
		return res, nil
	}

	if strings.HasPrefix(method, "_") && r.extMethod != nil {
		res, err := r.extMethod(ctx, method, raw)
		if err != nil {
			return nil, normalizeMethodError(method, err)
		}
		return res, nil
	}

	return nil, connection.NewMethodNotFoundError(method)
}

// DispatchNotification routes an incoming JSON-RPC notification.
// Notifications never return error responses across the wire.
// Unknown notifications that do not start with "_" are ignored silently.
func (r *MethodRouter) DispatchNotification(ctx context.Context, method string, raw json.RawMessage) error {
	if err := r.initState.Require(ctx, method); err != nil {
		return nil
	}

	if handler, ok := r.notifications[method]; ok {
		_ = handler(ctx, method, raw)
		return nil
	}

	if strings.HasPrefix(method, "_") && r.extNotification != nil {
		_ = r.extNotification(ctx, method, raw)
		return nil
	}

	return nil
}

// NewAgentRouter constructs a MethodRouter configured for all ACP v2 Agent methods and notifications.
func NewAgentRouter(agent Agent, initState *InitializationState) *MethodRouter {
	r := NewMethodRouter(initState)

	r.RegisterInitialize(agent.Initialize)

	r.RegisterMethod(MethodAuthLogin, makeEmptyMethodHandler(agent.Login, &schema.LoginAuthResponse{}))
	r.RegisterMethod(MethodAuthLogout, makeEmptyMethodHandler(agent.Logout, &schema.LogoutAuthResponse{}))
	r.RegisterMethod(MethodProvidersList, makeMethodHandler(agent.ListProviders))
	r.RegisterMethod(MethodProvidersSet, makeEmptyMethodHandler(agent.SetProvider, &schema.SetProviderResponse{}))
	r.RegisterMethod(MethodProvidersDisable, makeEmptyMethodHandler(agent.DisableProvider, &schema.DisableProviderResponse{}))
	r.RegisterMethod(MethodSessionNew, makeMethodHandler(agent.NewSession))
	r.RegisterMethod(MethodSessionList, makeMethodHandler(agent.ListSessions))
	r.RegisterMethod(MethodSessionDelete, makeEmptyMethodHandler(agent.DeleteSession, &schema.DeleteSessionResponse{}))
	r.RegisterMethod(MethodSessionFork, makeMethodHandler(agent.ForkSession))
	r.RegisterMethod(MethodSessionResume, makeMethodHandler(agent.ResumeSession))
	r.RegisterMethod(MethodSessionClose, makeEmptyMethodHandler(agent.CloseSession, &schema.CloseSessionResponse{}))
	r.RegisterMethod(MethodSessionSetConfigOption, makeMethodHandler(agent.SetConfigOption))
	r.RegisterMethod(MethodSessionPrompt, makeMethodHandler(agent.Prompt))
	r.RegisterMethod(MethodMcpMessage, makeMethodHandler(agent.McpMessage))
	r.RegisterMethod(MethodNesStart, makeMethodHandler(agent.StartNes))
	r.RegisterMethod(MethodNesSuggest, makeMethodHandler(agent.SuggestNes))
	r.RegisterMethod(MethodNesClose, makeEmptyMethodHandler(agent.CloseNes, &schema.CloseNesResponse{}))

	r.RegisterNotification(MethodSessionCancel, makeNotificationHandler(agent.CancelSession))
	r.RegisterNotification(MethodMcpMessage, makeNotificationHandler(agent.NotifyMcp))
	r.RegisterNotification(MethodNesAccept, makeNotificationHandler(agent.AcceptNes))
	r.RegisterNotification(MethodNesReject, makeNotificationHandler(agent.RejectNes))
	r.RegisterNotification(MethodDocumentDidOpen, makeNotificationHandler(agent.DidOpen))
	r.RegisterNotification(MethodDocumentDidChange, makeNotificationHandler(agent.DidChange))
	r.RegisterNotification(MethodDocumentDidClose, makeNotificationHandler(agent.DidClose))
	r.RegisterNotification(MethodDocumentDidSave, makeNotificationHandler(agent.DidSave))
	r.RegisterNotification(MethodDocumentDidFocus, makeNotificationHandler(agent.DidFocus))

	r.SetExtensionHandlers(agent.ExtMethod, agent.ExtNotification)

	return r
}

// NewClientRouter constructs a MethodRouter configured for all ACP v2 Client methods and notifications.
func NewClientRouter(client Client, initState *InitializationState) *MethodRouter {
	return newClientRouterWithHook(client, initState, nil)
}

func newClientRouterWithHook(client Client, initState *InitializationState, onUpdate func(schema.UpdateSessionNotification)) *MethodRouter {
	r := NewMethodRouter(initState)

	r.RegisterMethod(MethodSessionRequestPermission, makeMethodHandler(client.RequestPermission))
	r.RegisterMethod(MethodMcpConnect, makeMethodHandler(client.ConnectMcp))
	r.RegisterMethod(MethodMcpMessage, makeMethodHandler(client.McpMessage))
	r.RegisterMethod(MethodMcpDisconnect, makeEmptyMethodHandler(client.DisconnectMcp, &schema.DisconnectMcpResponse{}))
	r.RegisterMethod(MethodElicitationCreate, makeMethodHandler(client.CreateElicitation))

	r.RegisterNotification(MethodSessionUpdate, func(ctx context.Context, _ string, raw json.RawMessage) error {
		var notif schema.UpdateSessionNotification
		if err := decodeParams(raw, &notif); err != nil {
			return err
		}
		if onUpdate != nil {
			onUpdate(notif)
		}
		return client.SessionUpdate(ctx, notif)
	})
	r.RegisterNotification(MethodMcpMessage, makeNotificationHandler(client.NotifyMcp))
	r.RegisterNotification(MethodElicitationComplete, makeNotificationHandler(client.CompleteElicitation))

	r.SetExtensionHandlers(client.ExtMethod, client.ExtNotification)

	return r
}

func makeMethodHandler[Req any, Resp any](fn func(ctx context.Context, req Req) (Resp, error)) connection.MethodHandler {
	return func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var req Req
		if err := decodeParams(raw, &req); err != nil {
			return nil, err
		}
		return fn(ctx, req)
	}
}

func isNil(val any) bool {
	if val == nil {
		return true
	}
	v := reflect.ValueOf(val)
	switch v.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Interface:
		return v.IsNil()
	default:
		return false
	}
}

func makeEmptyMethodHandler[Req any, Resp any](fn func(ctx context.Context, req Req) (Resp, error), emptyDefault any) connection.MethodHandler {
	return func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var req Req
		if err := decodeParams(raw, &req); err != nil {
			return nil, err
		}
		res, err := fn(ctx, req)
		if err != nil {
			return nil, err
		}
		if isNil(res) {
			return emptyDefault, nil
		}
		return res, nil
	}
}

func makeNotificationHandler[Notif any](fn func(ctx context.Context, notif Notif) error) connection.NotificationHandler {
	return func(ctx context.Context, _ string, raw json.RawMessage) error {
		var notif Notif
		if err := decodeParams(raw, &notif); err != nil {
			return err
		}
		return fn(ctx, notif)
	}
}

func normalizeMethodError(method string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, connection.ErrMethodNotFound) {
		return connection.NewMethodNotFoundError(method)
	}
	return err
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

