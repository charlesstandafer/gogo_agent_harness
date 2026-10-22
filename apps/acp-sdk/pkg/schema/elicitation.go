package schema

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ElicitationAction defines the outcome action for an elicitation.
type ElicitationAction string

const (
	ElicitationActionAccept  ElicitationAction = "accept"
	ElicitationActionDecline ElicitationAction = "decline"
	ElicitationActionCancel  ElicitationAction = "cancel"
)

// ElicitationMode defines the presentation mode of the elicitation.
type ElicitationMode string

const (
	ElicitationModeForm ElicitationMode = "form"
	ElicitationModeURL  ElicitationMode = "url"
)

// CreateElicitationRequest is the payload for the "elicitation/create" RPC request.
// It can be scoped to either a Session (SessionID and optional ToolCallID) or a Request (RequestID).
// Setting both SessionID and RequestID is invalid.
type CreateElicitationRequest struct {
	Message         string          `json:"message"`
	Mode            ElicitationMode `json:"mode"`                      // "form", "url", or custom vendor string
	SessionID       string          `json:"sessionId,omitempty"`       // Session scope
	ToolCallID      string          `json:"toolCallId,omitempty"`      // Optional tool call within session
	RequestID       any             `json:"requestId,omitempty"`       // Request scope (outside session)
	RequestedSchema map[string]any  `json:"requestedSchema,omitempty"` // For mode "form"
	ElicitationID   string          `json:"elicitationId,omitempty"`   // For mode "url"
	URL             string          `json:"url,omitempty"`             // For mode "url"
	FieldMeta       map[string]any  `json:"_meta,omitempty"`
}

// Validate checks mutual exclusivity of SessionID vs RequestID and required fields.
func (r CreateElicitationRequest) Validate() error {
	if r.Message == "" {
		return errors.New("message is required")
	}
	hasSession := r.SessionID != ""
	hasRequest := r.RequestID != nil && r.RequestID != ""
	if hasSession && hasRequest {
		return errors.New("sessionId and requestId are mutually exclusive")
	}
	if !hasSession && !hasRequest {
		return errors.New("either sessionId or requestId must be provided")
	}
	return nil
}

// CreateElicitationResponse is the response to "elicitation/create".
type CreateElicitationResponse struct {
	Action    ElicitationAction `json:"action"`            // "accept", "decline", "cancel", or custom
	Content   map[string]any    `json:"content,omitempty"` // Provided content when accepted
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// NewAcceptElicitationResponse creates a successful elicitation response with user-provided content.
func NewAcceptElicitationResponse(content map[string]any) CreateElicitationResponse {
	return CreateElicitationResponse{
		Action:  ElicitationActionAccept,
		Content: content,
	}
}

// NewDeclineElicitationResponse creates a declined elicitation response.
func NewDeclineElicitationResponse() CreateElicitationResponse {
	return CreateElicitationResponse{
		Action: ElicitationActionDecline,
	}
}

// NewCancelElicitationResponse creates a cancelled elicitation response.
func NewCancelElicitationResponse() CreateElicitationResponse {
	return CreateElicitationResponse{
		Action: ElicitationActionCancel,
	}
}

// CompleteElicitationNotification is the payload for the "elicitation/complete" notification.
type CompleteElicitationNotification struct {
	ElicitationID string         `json:"elicitationId"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

// AnyElicitationResponse unmarshals into CreateElicitationResponse.
type AnyElicitationResponse struct {
	Response CreateElicitationResponse
}

func (a *AnyElicitationResponse) UnmarshalJSON(data []byte) error {
	var resp CreateElicitationResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return fmt.Errorf("unmarshal elicitation response: %w", err)
	}
	a.Response = resp
	return nil
}

func (a AnyElicitationResponse) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Response)
}
