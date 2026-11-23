package acp

import (
	"context"
	"sync"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

// InitPhase represents the lifecycle state of ACP v2 initialization.
type InitPhase int

const (
	PhaseUninitialized InitPhase = iota
	PhaseInitializing
	PhaseInitialized
	PhaseFailed
)

func (p InitPhase) String() string {
	switch p {
	case PhaseUninitialized:
		return "uninitialized"
	case PhaseInitializing:
		return "initializing"
	case PhaseInitialized:
		return "initialized"
	case PhaseFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// InitializationState manages the handshake state machine and validates ACP v2 protocol versions.
type InitializationState struct {
	mu               sync.Mutex
	phase            InitPhase
	failure          error
	ready            chan struct{}
	closeOnce        sync.Once
	allowLegacyProto bool
}

// NewInitializationState creates a new InitializationState in the uninitialized phase.
func NewInitializationState() *InitializationState {
	return &InitializationState{
		phase: PhaseUninitialized,
		ready: make(chan struct{}),
	}
}

// SetAllowLegacyProtocol configures whether the client accepts protocolVersion 1 in InitializeResponse
// from agents that negotiate v1/v2 compatibility (such as `agy acp`).
func (s *InitializationState) SetAllowLegacyProtocol(allow bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowLegacyProto = allow
}

// Phase returns the current InitPhase thread-safely.
func (s *InitializationState) Phase() InitPhase {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.phase
}

// Begin initiates the handshake when an initialize request is received or sent.
func (s *InitializationState) Begin(req schema.InitializeRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.phase != PhaseUninitialized {
		return connection.NewInvalidRequestError(map[string]string{
			"details": "ACP v2 connections may only be initialized once",
		})
	}

	if req.ProtocolVersion != ProtocolVersion {
		return connection.NewInvalidParamsError(map[string]any{
			"expectedProtocolVersion": ProtocolVersion,
			"receivedProtocolVersion": req.ProtocolVersion,
		})
	}

	s.phase = PhaseInitializing
	return nil
}

// Complete finishes the handshake when an initialize response is received or sent.
func (s *InitializationState) Complete(resp schema.InitializeResponse) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.phase != PhaseInitializing {
		return connection.NewInvalidRequestError(map[string]string{
			"details": "ACP v2 initialization is not in progress",
		})
	}

	if resp.ProtocolVersion != ProtocolVersion && !(s.allowLegacyProto && resp.ProtocolVersion == 1) {
		return connection.NewInvalidRequestError(map[string]any{
			"expectedProtocolVersion": ProtocolVersion,
			"receivedProtocolVersion": resp.ProtocolVersion,
		})
	}

	s.phase = PhaseInitialized
	s.closeOnce.Do(func() {
		close(s.ready)
	})
	return nil
}

// Fail records an initialization failure and wakes any pending waiters.
func (s *InitializationState) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.phase == PhaseInitialized {
		return
	}

	s.phase = PhaseFailed
	s.failure = err
	s.closeOnce.Do(func() {
		close(s.ready)
	})
}

// Initialized blocks until the connection has been initialized, fails, or ctx is cancelled.
func (s *InitializationState) Initialized(ctx context.Context) error {
	s.mu.Lock()
	phase := s.phase
	failure := s.failure
	ready := s.ready
	s.mu.Unlock()

	if phase == PhaseInitialized {
		return nil
	}
	if phase == PhaseFailed {
		if failure != nil {
			return failure
		}
		return connection.NewInvalidRequestError(map[string]string{
			"details": "ACP v2 initialization failed",
		})
	}

	select {
	case <-ready:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.phase == PhaseInitialized {
			return nil
		}
		if s.failure != nil {
			return s.failure
		}
		return connection.NewInvalidRequestError(map[string]string{
			"details": "ACP v2 connection has not been initialized",
		})
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Require asserts that the connection is initialized before executing the given method.
// If the connection is currently initializing, it blocks waiting for completion.
// If uninitialized, it returns a JSON-RPC -32600 Invalid Request error immediately.
func (s *InitializationState) Require(ctx context.Context, method string) error {
	s.mu.Lock()
	phase := s.phase
	s.mu.Unlock()

	if phase == PhaseInitialized {
		return nil
	}
	if phase == PhaseInitializing {
		return s.Initialized(ctx)
	}
	return connection.NewInvalidRequestError(map[string]string{
		"details": "ACP v2 connection must be initialized before '" + method + "'",
	})
}
