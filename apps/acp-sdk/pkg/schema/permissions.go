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

// PermissionSubject represents context about an operation requiring permission.
type PermissionSubject interface {
	PermissionSubjectType() string
}

// ToolCallPermissionSubject indicates permission is requested for a tool call.
type ToolCallPermissionSubject struct {
	Type     string         `json:"type"` // "tool_call"
	ToolCall ToolCallUpdate `json:"toolCall"`
}

func (s ToolCallPermissionSubject) PermissionSubjectType() string { return "tool_call" }

// CommandPermissionSubject indicates permission is requested before running a command.
type CommandPermissionSubject struct {
	Type       string  `json:"type"` // "command"
	Command    string  `json:"command"`
	Cwd        string  `json:"cwd"`
	ToolCallID *string `json:"toolCallId,omitempty"`
}

func (s CommandPermissionSubject) PermissionSubjectType() string { return "command" }

// GenericPermissionSubject represents a custom or extension permission subject.
type GenericPermissionSubject struct {
	Type  string         `json:"type"`
	Extra map[string]any `json:"-"`
}

func (s GenericPermissionSubject) PermissionSubjectType() string { return s.Type }

func (s GenericPermissionSubject) MarshalJSON() ([]byte, error) {
	m := make(map[string]any)
	for k, v := range s.Extra {
		m[k] = v
	}
	m["type"] = s.Type
	return json.Marshal(m)
}

// UnmarshalPermissionSubject parses JSON into a concrete PermissionSubject.
func UnmarshalPermissionSubject(data []byte) (PermissionSubject, error) {
	var raw struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal permission subject: %w", err)
	}
	switch raw.Type {
	case "tool_call":
		var s ToolCallPermissionSubject
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
		return s, nil
	case "command":
		var s CommandPermissionSubject
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
		return s, nil
	default:
		var extra map[string]any
		_ = json.Unmarshal(data, &extra)
		return GenericPermissionSubject{
			Type:  raw.Type,
			Extra: extra,
		}, nil
	}
}

// AnyPermissionSubject wraps a polymorphic PermissionSubject for JSON unmarshaling.
type AnyPermissionSubject struct {
	Subject PermissionSubject
}

func (a *AnyPermissionSubject) UnmarshalJSON(data []byte) error {
	s, err := UnmarshalPermissionSubject(data)
	if err != nil {
		return err
	}
	a.Subject = s
	return nil
}

func (a AnyPermissionSubject) MarshalJSON() ([]byte, error) {
	if a.Subject == nil {
		return []byte("null"), nil
	}
	return json.Marshal(a.Subject)
}

// PermissionToolCallRef is kept for legacy draft compatibility.
type PermissionToolCallRef struct {
	ToolCallID string         `json:"toolCallId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// RequestPermissionRequest is the payload for the "session/request_permission" RPC request.
type RequestPermissionRequest struct {
	SessionID   string                 `json:"sessionId"`
	Title       string                 `json:"title,omitempty"`
	Description *string                `json:"description,omitempty"`
	Subject     *AnyPermissionSubject  `json:"subject,omitempty"`
	Options     []PermissionOption     `json:"options"`
	ToolCall    *PermissionToolCallRef `json:"toolCall,omitempty"`
	FieldMeta   map[string]any         `json:"_meta,omitempty"`
}

// RequestPermissionResponse is the response to "session/request_permission".
type RequestPermissionResponse struct {
	Outcome   AnyPermissionOutcome `json:"outcome"`
	FieldMeta map[string]any       `json:"_meta,omitempty"`
}

