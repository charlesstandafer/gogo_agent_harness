package acp_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestInitializationState_Phases(t *testing.T) {
	state := acp.NewInitializationState()
	if state.Phase() != acp.PhaseUninitialized {
		t.Fatalf("expected PhaseUninitialized, got %v", state.Phase())
	}

	req := schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "test-client",
			Version: "1.0.0",
		},
	}
	if err := state.Begin(req); err != nil {
		t.Fatalf("Begin failed: %v", err)
	}
	if state.Phase() != acp.PhaseInitializing {
		t.Fatalf("expected PhaseInitializing, got %v", state.Phase())
	}

	// Cannot begin again
	err := state.Begin(req)
	if err == nil {
		t.Fatal("expected error on double Begin, got nil")
	}
	var reqErr *connection.RequestError
	if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidRequest {
		t.Fatalf("expected CodeInvalidRequest (-32600), got %v", err)
	}

	resp := schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "test-agent",
			Version: "1.0.0",
		},
	}
	if err := state.Complete(resp); err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if state.Phase() != acp.PhaseInitialized {
		t.Fatalf("expected PhaseInitialized, got %v", state.Phase())
	}

	// Cannot complete again
	if err := state.Complete(resp); err == nil {
		t.Fatal("expected error on double Complete, got nil")
	}
}

func TestInitializationState_ProtocolVersionValidation(t *testing.T) {
	t.Run("rejects request with mismatched version with code -32602", func(t *testing.T) {
		state := acp.NewInitializationState()
		req := schema.InitializeRequest{
			ProtocolVersion: 1, // legacy v1
			Info: schema.Implementation{
				Name:    "legacy-client",
				Version: "1.0.0",
			},
		}

		err := state.Begin(req)
		if err == nil {
			t.Fatal("expected error for mismatched version, got nil")
		}

		var reqErr *connection.RequestError
		if !errors.As(err, &reqErr) {
			t.Fatalf("expected *connection.RequestError, got %T", err)
		}
		if reqErr.Code != connection.CodeInvalidParams {
			t.Errorf("expected code -32602 (CodeInvalidParams), got %d", reqErr.Code)
		}
		dataMap, ok := reqErr.Data.(map[string]any)
		if !ok || dataMap["expectedProtocolVersion"] != acp.ProtocolVersion || dataMap["receivedProtocolVersion"] != 1 {
			t.Errorf("unexpected error data: %+v", reqErr.Data)
		}
	})

	t.Run("rejects response with mismatched version with code -32600", func(t *testing.T) {
		state := acp.NewInitializationState()
		_ = state.Begin(schema.InitializeRequest{
			ProtocolVersion: acp.ProtocolVersion,
		})

		resp := schema.InitializeResponse{
			ProtocolVersion: 99, // mismatched
		}

		err := state.Complete(resp)
		if err == nil {
			t.Fatal("expected error for mismatched response version, got nil")
		}

		var reqErr *connection.RequestError
		if !errors.As(err, &reqErr) {
			t.Fatalf("expected *connection.RequestError, got %T", err)
		}
		if reqErr.Code != connection.CodeInvalidRequest {
			t.Errorf("expected code -32600 (CodeInvalidRequest), got %d", reqErr.Code)
		}
	})
}

func TestInitializationState_Require(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects calls before initialize with code -32600", func(t *testing.T) {
		state := acp.NewInitializationState()
		err := state.Require(ctx, "session/new")
		if err == nil {
			t.Fatal("expected error before initialize, got nil")
		}

		var reqErr *connection.RequestError
		if !errors.As(err, &reqErr) || reqErr.Code != connection.CodeInvalidRequest {
			t.Fatalf("expected CodeInvalidRequest (-32600), got %v", err)
		}
	})

	t.Run("allows calls when initialized", func(t *testing.T) {
		state := acp.NewInitializationState()
		_ = state.Begin(schema.InitializeRequest{ProtocolVersion: acp.ProtocolVersion})
		_ = state.Complete(schema.InitializeResponse{ProtocolVersion: acp.ProtocolVersion})

		if err := state.Require(ctx, "session/new"); err != nil {
			t.Fatalf("expected success, got %v", err)
		}
	})
}

func TestInitializationState_ConcurrentWait(t *testing.T) {
	state := acp.NewInitializationState()
	_ = state.Begin(schema.InitializeRequest{ProtocolVersion: acp.ProtocolVersion})

	const numWaiters = 10
	var wg sync.WaitGroup
	wg.Add(numWaiters)
	results := make([]error, numWaiters)

	for i := 0; i < numWaiters; i++ {
		idx := i
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			results[idx] = state.Require(ctx, "session/prompt")
		}()
	}

	// Give goroutines a moment to enter wait
	time.Sleep(50 * time.Millisecond)

	// Complete initialization
	if err := state.Complete(schema.InitializeResponse{ProtocolVersion: acp.ProtocolVersion}); err != nil {
		t.Fatalf("Complete failed: %v", err)
	}

	wg.Wait()

	for i, res := range results {
		if res != nil {
			t.Errorf("waiter %d failed: %v", i, res)
		}
	}
}

func TestInitializationState_Failure(t *testing.T) {
	state := acp.NewInitializationState()
	_ = state.Begin(schema.InitializeRequest{ProtocolVersion: acp.ProtocolVersion})

	var wg sync.WaitGroup
	wg.Add(1)
	var waiterErr error

	go func() {
		defer wg.Done()
		waiterErr = state.Require(context.Background(), "session/prompt")
	}()

	time.Sleep(20 * time.Millisecond)
	simulatedErr := errors.New("network failure during handshake")
	state.Fail(simulatedErr)

	wg.Wait()

	if !errors.Is(waiterErr, simulatedErr) {
		t.Fatalf("expected simulated error, got %v", waiterErr)
	}
}

func TestInitializationState_ContextCancel(t *testing.T) {
	state := acp.NewInitializationState()
	_ = state.Begin(schema.InitializeRequest{ProtocolVersion: acp.ProtocolVersion})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	err := state.Require(ctx, "session/prompt")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
}
