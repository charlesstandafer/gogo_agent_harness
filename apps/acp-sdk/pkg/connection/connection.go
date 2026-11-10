package connection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/task"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// StreamDirection indicates whether a message is incoming or outgoing.
type StreamDirection string

const (
	StreamDirectionIncoming StreamDirection = "incoming"
	StreamDirectionOutgoing StreamDirection = "outgoing"
)

// StreamEvent represents an observed JSON-RPC message.
type StreamEvent struct {
	Direction StreamDirection
	Message   map[string]any
}

// StreamObserver receives observed JSON-RPC messages for debugging or telemetry.
type StreamObserver func(event StreamEvent)

// MethodHandler handles incoming JSON-RPC requests that expect a response.
type MethodHandler func(ctx context.Context, method string, params json.RawMessage) (any, error)

// NotificationHandler handles incoming JSON-RPC notifications.
type NotificationHandler func(ctx context.Context, method string, params json.RawMessage) error

type jsonrpcMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *RequestError    `json:"error,omitempty"`
}

type responseOutcome struct {
	result json.RawMessage
	err    *RequestError
}

// ConnectionOption configures a Connection.
type ConnectionOption func(*Connection)

// WithObserver adds a stream observer to the Connection.
func WithObserver(observer StreamObserver) ConnectionOption {
	return func(c *Connection) {
		if observer != nil {
			c.observers = append(c.observers, observer)
		}
	}
}

// Connection implements a full bidirectional JSON-RPC 2.0 connection
// with supervisor-governed task lifecycles and cancellation propagation.
type Connection struct {
	transport           transport.Transport
	supervisor          *task.TaskSupervisor
	nextRequestID       atomic.Int64
	pendingMu           sync.Mutex
	pending             map[string]chan responseOutcome
	incomingMu          sync.Mutex
	incomingCancels     map[string]context.CancelFunc
	cancelledEarly      map[string]struct{}
	reqWg               sync.WaitGroup
	observersMu         sync.RWMutex
	observers           []StreamObserver
	methodHandler       MethodHandler
	notificationHandler NotificationHandler
	notifMu             sync.Mutex
	notifQueue          []jsonrpcMessage
	notifSignal         chan struct{}

	closed    atomic.Bool
	closeOnce sync.Once
}

// NewConnection creates a new Connection over the given transport.
func NewConnection(tr transport.Transport, methodH MethodHandler, notifH NotificationHandler, opts ...ConnectionOption) *Connection {
	sup := task.NewTaskSupervisor("acp.Connection", context.Background())
	c := &Connection{
		transport:           tr,
		supervisor:          sup,
		pending:             make(map[string]chan responseOutcome),
		incomingCancels:     make(map[string]context.CancelFunc),
		cancelledEarly:      make(map[string]struct{}),
		methodHandler:       methodH,
		notificationHandler: notifH,
		notifSignal:         make(chan struct{}, 1),
	}

	for _, opt := range opts {
		opt(c)
	}

	_, _ = sup.Go(c.notificationLoop)
	_, _ = sup.Go(c.receiveLoop)
	return c
}

// AddObserver registers a stream observer to monitor incoming and outgoing wire messages.
func (c *Connection) AddObserver(observer StreamObserver) {
	if observer == nil {
		return
	}
	c.observersMu.Lock()
	defer c.observersMu.Unlock()
	c.observers = append(c.observers, observer)
}

func (c *Connection) notifyObservers(dir StreamDirection, raw []byte) {
	c.observersMu.RLock()
	if len(c.observers) == 0 {
		c.observersMu.RUnlock()
		return
	}
	observers := make([]StreamObserver, len(c.observers))
	copy(observers, c.observers)
	c.observersMu.RUnlock()

	var msg map[string]any
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}

	event := StreamEvent{
		Direction: dir,
		Message:   msg,
	}

	for _, obs := range observers {
		obs(event)
	}
}

// SendRequest sends a JSON-RPC request and blocks until a response is received or ctx is cancelled.
// If ctx is cancelled before the response arrives, a $/cancel_request notification is automatically sent.
func (c *Connection) SendRequest(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if c.closed.Load() {
		return nil, ErrConnectionClosed
	}

	idNum := c.nextRequestID.Add(1)
	idBytes, _ := json.Marshal(idNum)
	rawID := json.RawMessage(idBytes)
	idKey := string(rawID)

	var paramsBytes json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("marshal params: %w", err)
		}
		paramsBytes = b
	}

	msg := jsonrpcMessage{
		JSONRPC: "2.0",
		ID:      &rawID,
		Method:  method,
		Params:  paramsBytes,
	}

	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	respChan := make(chan responseOutcome, 1)

	c.pendingMu.Lock()
	if c.closed.Load() {
		c.pendingMu.Unlock()
		return nil, ErrConnectionClosed
	}
	c.pending[idKey] = respChan
	c.pendingMu.Unlock()

	if err := c.transport.Send(ctx, msgBytes); err != nil {
		c.pendingMu.Lock()
		delete(c.pending, idKey)
		c.pendingMu.Unlock()
		return nil, err
	}

	c.notifyObservers(StreamDirectionOutgoing, msgBytes)

	select {
	case <-ctx.Done():
		c.pendingMu.Lock()
		_, stillPending := c.pending[idKey]
		delete(c.pending, idKey)
		c.pendingMu.Unlock()

		if stillPending {
			// Notify peer to cancel execution of this request
			_ = c.SendNotification(context.Background(), schema.MethodCancelRequest, map[string]any{
				"requestId": idNum,
			})
		}
		return nil, ctx.Err()

	case <-c.supervisor.Context().Done():
		c.pendingMu.Lock()
		delete(c.pending, idKey)
		c.pendingMu.Unlock()
		return nil, ErrConnectionClosed

	case outcome, ok := <-respChan:
		if !ok {
			return nil, ErrConnectionClosed
		}
		if outcome.err != nil {
			return nil, outcome.err
		}
		return outcome.result, nil
	}
}

// SendNotification sends a JSON-RPC notification without expecting a response.
func (c *Connection) SendNotification(ctx context.Context, method string, params any) error {
	if c.closed.Load() {
		return ErrConnectionClosed
	}

	var paramsBytes json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("marshal params: %w", err)
		}
		paramsBytes = b
	}

	msg := jsonrpcMessage{
		JSONRPC: "2.0",
		Method:  method,
		Params:  paramsBytes,
	}

	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}

	if err := c.transport.Send(ctx, msgBytes); err != nil {
		return err
	}

	c.notifyObservers(StreamDirectionOutgoing, msgBytes)
	return nil
}

func (c *Connection) receiveLoop(ctx context.Context) error {
	defer func() {
		if !c.closed.Load() {
			c.reqWg.Wait()
			c.drainNotifications(ctx)
		}
		c.cleanupOnDisconnect()
	}()

	for {
		raw, err := c.transport.Receive(ctx)
		if err != nil {
			return err
		}

		c.notifyObservers(StreamDirectionIncoming, raw)

		var msg jsonrpcMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}

		c.processMessage(msg)
	}
}

func (c *Connection) closeTransportAndPending() error {
	var transportErr error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		transportErr = c.transport.Close()

		c.pendingMu.Lock()
		for _, ch := range c.pending {
			close(ch)
		}
		c.pending = make(map[string]chan responseOutcome)
		c.pendingMu.Unlock()
	})
	return transportErr
}

func (c *Connection) cleanupOnDisconnect() {
	_ = c.closeTransportAndPending()
	go func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = c.supervisor.Shutdown(shutdownCtx)
	}()
}

// Close gracefully closes the connection, terminating background loops and pending requests.
func (c *Connection) Close() error {
	transportErr := c.closeTransportAndPending()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = c.supervisor.Shutdown(shutdownCtx)

	return transportErr
}

func (c *Connection) processMessage(msg jsonrpcMessage) {
	// 1. Cancel request notification
	if msg.Method == schema.MethodCancelRequest && msg.ID == nil {
		c.handleCancelRequest(msg.Params)
		return
	}

	// 2. Incoming request
	if msg.Method != "" && msg.ID != nil {
		idKey := string(*msg.ID)
		isInit := msg.Method == schema.MethodInitialize
		var initDone chan struct{}
		if isInit {
			initDone = make(chan struct{})
		}

		c.reqWg.Add(1)
		reqCtx, cancel := context.WithCancel(c.supervisor.Context())
		c.incomingMu.Lock()
		if _, alreadyCancelled := c.cancelledEarly[idKey]; alreadyCancelled {
			cancel()
			delete(c.cancelledEarly, idKey)
		}
		c.incomingCancels[idKey] = cancel
		c.incomingMu.Unlock()

		if _, err := c.supervisor.Go(func(ctx context.Context) error {
			defer c.reqWg.Done()
			if isInit {
				defer close(initDone)
			}

			defer func() {
				c.incomingMu.Lock()
				delete(c.incomingCancels, idKey)
				delete(c.cancelledEarly, idKey)
				c.incomingMu.Unlock()
				cancel()
			}()

			var resp jsonrpcMessage
			resp.JSONRPC = "2.0"
			resp.ID = msg.ID

			if reqCtx.Err() != nil {
				resp.Error = NewRequestCancelledError()
			} else if c.methodHandler == nil {
				resp.Error = NewMethodNotFoundError(msg.Method)
			} else {
				res, err := c.methodHandler(reqCtx, msg.Method, msg.Params)
				if reqCtx.Err() != nil {
					resp.Error = NewRequestCancelledError()
				} else if err != nil {
					var reqErr *RequestError
					if errors.As(err, &reqErr) {
						resp.Error = reqErr
					} else if errors.Is(err, ErrMethodNotFound) {
						resp.Error = NewMethodNotFoundError(msg.Method)
					} else {
						resp.Error = NewInternalError(err.Error())
					}
				} else {
					resBytes, err := json.Marshal(res)
					if err != nil {
						resp.Error = NewInternalError(fmt.Sprintf("marshal result: %v", err))
					} else {
						resp.Result = resBytes
					}
				}
			}

			respBytes, err := json.Marshal(resp)
			if err == nil && !c.closed.Load() {
				_ = c.transport.Send(context.Background(), respBytes)
				c.notifyObservers(StreamDirectionOutgoing, respBytes)
			}
			return nil
		}); err != nil {
			c.reqWg.Done()
			if isInit {
				close(initDone)
			}
		} else if isInit {
			select {
			case <-initDone:
			case <-c.supervisor.Context().Done():
			}
		}
		return
	}

	// 3. Incoming notification
	if msg.Method != "" && msg.ID == nil {
		if c.notificationHandler != nil {
			c.notifMu.Lock()
			c.notifQueue = append(c.notifQueue, msg)
			c.notifMu.Unlock()
			select {
			case c.notifSignal <- struct{}{}:
			default:
			}
		}
		return
	}

	// 4. Incoming response
	if msg.ID != nil {
		idKey := string(*msg.ID)
		c.pendingMu.Lock()
		ch, exists := c.pending[idKey]
		if exists {
			delete(c.pending, idKey)
		}
		c.pendingMu.Unlock()

		if exists {
			ch <- responseOutcome{
				result: msg.Result,
				err:    msg.Error,
			}
			close(ch)
		}
	}
}

func (c *Connection) handleCancelRequest(params json.RawMessage) {
	var raw struct {
		RequestID any `json:"requestId"`
	}
	if err := json.Unmarshal(params, &raw); err != nil {
		return
	}

	idBytes, err := json.Marshal(raw.RequestID)
	if err != nil {
		return
	}
	idKey := string(idBytes)

	c.incomingMu.Lock()
	cancel, found := c.incomingCancels[idKey]
	if found && cancel != nil {
		cancel()
	} else {
		c.cancelledEarly[idKey] = struct{}{}
	}
	c.incomingMu.Unlock()
}

func (c *Connection) notificationLoop(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.notifSignal:
			c.drainNotifications(ctx)
		}
	}
}

func (c *Connection) drainNotifications(ctx context.Context) {
	for {
		c.notifMu.Lock()
		if len(c.notifQueue) == 0 {
			c.notifMu.Unlock()
			return
		}
		msg := c.notifQueue[0]
		c.notifQueue[0] = jsonrpcMessage{}
		c.notifQueue = c.notifQueue[1:]
		c.notifMu.Unlock()

		if c.notificationHandler != nil {
			_ = c.notificationHandler(ctx, msg.Method, msg.Params)
		}
	}
}

// Done returns a channel that is closed when the connection is closed.
func (c *Connection) Done() <-chan struct{} {
	return c.supervisor.Context().Done()
}
