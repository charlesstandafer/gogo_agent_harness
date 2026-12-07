// Package provider defines the LLM provider boundary for the no-harness engine,
// including an OpenAI-compatible HTTP SSE client and a deterministic fake
// provider for offline testing.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

// DeltaKind identifies a streaming chunk emitted by a Provider.
type DeltaKind string

const (
	// DeltaText is an assistant message text chunk.
	DeltaText DeltaKind = "text"
	// DeltaThought is an assistant reasoning/thought chunk.
	DeltaThought DeltaKind = "thought"
)

// Delta is one incremental chunk emitted during a model call.
type Delta struct {
	Kind DeltaKind
	Text string
}

// ToolCall represents one model-requested tool invocation.
type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

// Request is the complete payload sent to a Provider for one turn.
type Request struct {
	Model           string
	SystemPrompt    string
	Items           []session.Item
	Tools           []map[string]any
	ReasoningEffort string
}

// Response is the finalized output of one Provider turn.
type Response struct {
	Text      string
	Thought   string
	ToolCalls []ToolCall
	Usage     meter.Usage
	Refusal   string
}

// Provider executes one model turn, streaming deltas to onDelta if non-nil.
type Provider interface {
	Generate(ctx context.Context, req Request, onDelta func(Delta)) (*Response, error)
}

// APIError represents an HTTP/API failure returned by a model provider.
type APIError struct {
	StatusCode int
	Code       string
	Body       string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("provider api error (http %d, %s): %s", e.StatusCode, e.Code, e.Body)
	}
	return fmt.Sprintf("provider api error (http %d): %s", e.StatusCode, e.Body)
}

// RejectsTranscriptEdit reports whether the error indicates the provider
// rejected a malformed or structurally invalid model-edited transcript.
func (e *APIError) RejectsTranscriptEdit() bool {
	return e.StatusCode == 400 || e.StatusCode == 422
}

// IsContextOverflow reports whether the error indicates the context window was exceeded.
func (e *APIError) IsContextOverflow() bool {
	low := strings.ToLower(e.Code + " " + e.Body)
	return strings.Contains(low, "context_length_exceeded") ||
		strings.Contains(low, "context window") ||
		strings.Contains(low, "maximum context") ||
		strings.Contains(low, "prompt is too long")
}
