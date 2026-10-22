package schema

import "errors"

// StopReason defines why the agent completed or stopped active session work.
// Stop reasons are reported via StateUpdate session updates in ACP v2.
type StopReason string

const (
	StopReasonEndTurn         StopReason = "end_turn"
	StopReasonMaxTokens       StopReason = "max_tokens"
	StopReasonMaxTurnRequests StopReason = "max_turn_requests"
	StopReasonRefusal         StopReason = "refusal"
	StopReasonCancelled       StopReason = "cancelled"
)

// PromptRequest is the payload for the "session/prompt" RPC request.
// It contains the target session ID and the user's content prompt blocks.
type PromptRequest struct {
	SessionID string            `json:"sessionId"`
	Prompt    []AnyContentBlock `json:"prompt"`
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// Validate checks that required fields are populated.
func (r PromptRequest) Validate() error {
	if r.SessionID == "" {
		return errors.New("sessionId is required")
	}
	if len(r.Prompt) == 0 {
		return errors.New("prompt content blocks cannot be empty")
	}
	return nil
}

// PromptResponse is the response acknowledging that a user prompt was inserted into the ACP conversation.
// Processing and completion are reported separately through state_update session updates.
// Notice: In ACP v2, PromptResponse MUST NOT contain stopReason.
type PromptResponse struct {
	MessageID string         `json:"messageId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// Validate checks that required messageId is populated.
func (r PromptResponse) Validate() error {
	if r.MessageID == "" {
		return errors.New("messageId is required")
	}
	return nil
}

// CancelSessionNotification is the payload for the "session/cancel" notification.
type CancelSessionNotification struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// CancelNotification is an alias for CancelSessionNotification for backward compatibility.
type CancelNotification = CancelSessionNotification

// CancelRequestNotification is the payload for the "$/cancel_request" notification.
type CancelRequestNotification struct {
	RequestID any            `json:"requestId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
