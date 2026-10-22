package schema

import (
	"encoding/json"
	"fmt"
)

// ElicitationAction defines the outcome action for an elicitation.
type ElicitationAction string

const (
	ElicitationActionAccept  ElicitationAction = "accept"
	ElicitationActionDecline ElicitationAction = "decline"
	ElicitationActionCancel  ElicitationAction = "cancel"
)

// CreateElicitationRequest is the payload for the "elicitation/create" RPC request.
type CreateElicitationRequest struct {
	SessionID string         `json:"sessionId,omitempty"`
	Message   string         `json:"message"`
	Mode      map[string]any `json:"mode,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// CreateElicitationResponse is the response to "elicitation/create".
type CreateElicitationResponse struct {
	Action    ElicitationAction `json:"action"` // "accept", "decline", or "cancel"
	Value     any               `json:"value,omitempty"`
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// NewAcceptElicitationResponse creates a successful elicitation response.
func NewAcceptElicitationResponse(value any) CreateElicitationResponse {
	return CreateElicitationResponse{
		Action: ElicitationActionAccept,
		Value:  value,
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
