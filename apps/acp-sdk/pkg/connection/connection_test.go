package connection_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

func TestConnection(t *testing.T) {
	t.Run("RequestAndResponse", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair()
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		c2 := connection.NewConnection(t2, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			if method == "echo" {
				return map[string]string{"message": "pong"}, nil
			}
			return nil, connection.NewMethodNotFoundError(method)
		}, nil)
		defer func() { _ = c2.Close() }()

		c1 := connection.NewConnection(t1, nil, nil)
		defer func() { _ = c1.Close() }()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		respBytes, err := c1.SendRequest(ctx, "echo", map[string]string{"message": "ping"})
		if err != nil {
			t.Fatalf("SendRequest: %v", err)
		}

		var res map[string]string
		if err := json.Unmarshal(respBytes, &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if res["message"] != "pong" {
			t.Fatalf("expected pong, got %v", res["message"])
		}
	})

	t.Run("CancellationPropagation", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair()
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		handlerCancelled := make(chan struct{})

		c2 := connection.NewConnection(t2, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			if method == "slow" {
				select {
				case <-ctx.Done():
					close(handlerCancelled)
					return nil, ctx.Err()
				case <-time.After(3 * time.Second):
					return "done", nil
				}
			}
			return nil, nil
		}, nil)
		defer func() { _ = c2.Close() }()

		c1 := connection.NewConnection(t1, nil, nil)
		defer func() { _ = c1.Close() }()

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		_, err := c1.SendRequest(ctx, "slow", nil)
		if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context deadline exceeded, got %v", err)
		}

		select {
		case <-handlerCancelled:
			// Peer received $/cancel_request and canceled the handler
		case <-time.After(1 * time.Second):
			t.Fatal("handler was not cancelled by peer $/cancel_request")
		}
	})

	t.Run("StreamObservers", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair()
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		var observerCalls atomic.Int64
		c1 := connection.NewConnection(t1, nil, nil, connection.WithObserver(func(event connection.StreamEvent) {
			observerCalls.Add(1)
		}))
		defer func() { _ = c1.Close() }()

		c2 := connection.NewConnection(t2, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			return "ok", nil
		}, nil)
		defer func() { _ = c2.Close() }()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		_, err := c1.SendRequest(ctx, "test", nil)
		if err != nil {
			t.Fatalf("SendRequest: %v", err)
		}

		// At least outgoing request and incoming response observed
		if observerCalls.Load() < 2 {
			t.Fatalf("expected at least 2 observed events, got %d", observerCalls.Load())
		}
	})

	t.Run("ConcurrentRequests", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair(200)
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		c2 := connection.NewConnection(t2, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			return "pong", nil
		}, nil)
		defer func() { _ = c2.Close() }()

		c1 := connection.NewConnection(t1, nil, nil)
		defer func() { _ = c1.Close() }()

		const count = 50
		var wg sync.WaitGroup
		wg.Add(count)

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		for i := 0; i < count; i++ {
			go func() {
				defer wg.Done()
				res, err := c1.SendRequest(ctx, "ping", nil)
				if err != nil {
					t.Errorf("SendRequest failed: %v", err)
					return
				}
				if string(res) != `"pong"` {
					t.Errorf("unexpected response: %s", string(res))
				}
			}()
		}

		wg.Wait()
	})

	t.Run("EarlyCancellation", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair(10)
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		handlerInvoked := atomic.Bool{}
		c2 := connection.NewConnection(t2, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			handlerInvoked.Store(true)
			return "done", nil
		}, nil)
		defer func() { _ = c2.Close() }()

		// Direct transport sends to t1 so c2 receives them in specific order:
		// 1. cancel request 42 before request 42 arrives
		cancelMsg := []byte(`{"jsonrpc":"2.0","method":"$/cancel_request","params":{"requestId":42}}`)
		if err := t1.Send(context.Background(), cancelMsg); err != nil {
			t.Fatalf("send cancel: %v", err)
		}

		// 2. Now send request 42
		reqMsg := []byte(`{"jsonrpc":"2.0","id":42,"method":"slow_job","params":{}}`)
		if err := t1.Send(context.Background(), reqMsg); err != nil {
			t.Fatalf("send req: %v", err)
		}

		// Read response from t1
		respCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		respBytes, err := t1.Receive(respCtx)
		if err != nil {
			t.Fatalf("receive response: %v", err)
		}

		var resp struct {
			ID    int `json:"id"`
			Error *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(respBytes, &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}

		if resp.Error == nil || resp.Error.Code != -32800 {
			t.Fatalf("expected error code -32800 (RequestCancelled), got %+v", resp.Error)
		}
	})
}

