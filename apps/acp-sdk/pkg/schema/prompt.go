package schema

// StopReason defines why the agent completed the prompt.
type StopReason string

const (
	StopReasonEndTurn   StopReason = "end_turn"
	StopReasonMaxTokens StopReason = "max_tokens"
	StopReasonCancelled StopReason = "cancelled"
	StopReasonRefusal   StopReason = "refusal"
)

// PromptRequest is the payload for the "session/prompt" RPC request.
type PromptRequest struct {
	SessionID string            `json:"sessionId"`
	Prompt    []AnyContentBlock `json:"prompt"`
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// PromptResponse is the response to "session/prompt".
type PromptResponse struct {
	StopReason StopReason     `json:"stopReason"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// CancelNotification is the payload for the "session/cancel" notification.
type CancelNotification struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
