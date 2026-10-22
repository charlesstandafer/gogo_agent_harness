package schema

import (
	"encoding/json"
	"fmt"
)

// PermissionOptionKind indicates whether the option allows, rejects, or configures the permission.
type PermissionOptionKind string

const (
	PermissionOptionKindAllowOnce   PermissionOptionKind = "allow_once"
	PermissionOptionKindAllowAlways PermissionOptionKind = "allow_always"
	PermissionOptionKindRejectOnce  PermissionOptionKind = "reject_once"
	PermissionOptionKindRejectAll   PermissionOptionKind = "reject_all"
)

// PermissionOption describes an option the user can select when permissions are requested.
type PermissionOption struct {
	OptionID  string               `json:"optionId"`
	Name      string               `json:"name"`
	Kind      PermissionOptionKind `json:"kind"`
	FieldMeta map[string]any       `json:"_meta,omitempty"`
}

// PermissionOutcome is an interface implemented by AllowedOutcome and DeniedOutcome.
type PermissionOutcome interface {
	PermissionOutcomeType() string
}

// AllowedOutcome indicates the permission was granted by selecting an option.
type AllowedOutcome struct {
	Outcome   string         `json:"outcome"` // "selected"
	OptionID  string         `json:"optionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (o AllowedOutcome) PermissionOutcomeType() string { return "selected" }

// DeniedOutcome indicates the permission was cancelled or denied.
type DeniedOutcome struct {
	Outcome   string         `json:"outcome"` // "cancelled"
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (o DeniedOutcome) PermissionOutcomeType() string { return "cancelled" }

// UnmarshalPermissionOutcome parses raw JSON into AllowedOutcome or DeniedOutcome.
func UnmarshalPermissionOutcome(data []byte) (PermissionOutcome, error) {
	var raw struct {
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal permission outcome: %w", err)
	}
	switch raw.Outcome {
	case "selected":
		var a AllowedOutcome
		if err := json.Unmarshal(data, &a); err != nil {
			return nil, err
		}
		return a, nil
	case "cancelled":
		var d DeniedOutcome
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, err
		}
		return d, nil
	default:
		return nil, fmt.Errorf("unknown permission outcome: %q", raw.Outcome)
	}
}

// AnyPermissionOutcome unmarshals into a concrete PermissionOutcome.
type AnyPermissionOutcome struct {
	Outcome PermissionOutcome
}

func (a *AnyPermissionOutcome) UnmarshalJSON(data []byte) error {
	o, err := UnmarshalPermissionOutcome(data)
	if err != nil {
		return err
	}
	a.Outcome = o
	return nil
}

func (a AnyPermissionOutcome) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Outcome)
}

// PermissionToolCallRef is the tool call reference inside RequestPermissionRequest.
type PermissionToolCallRef struct {
	ToolCallID string         `json:"toolCallId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// RequestPermissionRequest is the payload for the "session/request_permission" RPC request.
type RequestPermissionRequest struct {
	SessionID string                `json:"sessionId"`
	ToolCall  PermissionToolCallRef `json:"toolCall"`
	Options   []PermissionOption    `json:"options"`
	FieldMeta map[string]any        `json:"_meta,omitempty"`
}

// RequestPermissionResponse is the response to "session/request_permission".
type RequestPermissionResponse struct {
	Outcome   AnyPermissionOutcome `json:"outcome"`
	FieldMeta map[string]any       `json:"_meta,omitempty"`
}
