package schema

import (
	"encoding/json"
	"fmt"
)

// SessionUpdate is the interface implemented by all session update types.
type SessionUpdate interface {
	SessionUpdateKind() string
}

// AgentMessageChunk delivers a chunk of text or other content from the agent.
type AgentMessageChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "agent_message_chunk"
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u AgentMessageChunk) SessionUpdateKind() string { return "agent_message_chunk" }

// AgentThoughtChunk delivers a chunk of internal reasoning/thought from the agent.
type AgentThoughtChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "agent_thought_chunk"
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u AgentThoughtChunk) SessionUpdateKind() string { return "agent_thought_chunk" }

// UserMessageChunk delivers user input.
type UserMessageChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "user_message_chunk"
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u UserMessageChunk) SessionUpdateKind() string { return "user_message_chunk" }

// ToolCallStart represents the initial invocation of a tool call.
type ToolCallStart struct {
	SessionUpdate string               `json:"sessionUpdate"` // "tool_call"
	ToolCallID    string               `json:"toolCallId"`
	Title         string               `json:"title,omitempty"`
	Kind          string               `json:"kind,omitempty"`
	Status        string               `json:"status,omitempty"`
	Locations     []ToolCallLocation   `json:"locations,omitempty"`
	RawInput      any                  `json:"rawInput,omitempty"`
	Content       []AnyToolCallContent `json:"content,omitempty"`
	FieldMeta     map[string]any       `json:"_meta,omitempty"`
}

func (u ToolCallStart) SessionUpdateKind() string { return "tool_call" }

// ToolCallProgress represents an update to an ongoing tool call.
type ToolCallProgress struct {
	SessionUpdate string               `json:"sessionUpdate"` // "tool_call_update"
	ToolCallID    string               `json:"toolCallId"`
	Title         string               `json:"title,omitempty"`
	Kind          string               `json:"kind,omitempty"`
	Status        string               `json:"status,omitempty"`
	Locations     []ToolCallLocation   `json:"locations,omitempty"`
	RawInput      any                  `json:"rawInput,omitempty"`
	RawOutput     any                  `json:"rawOutput,omitempty"`
	Content       []AnyToolCallContent `json:"content,omitempty"`
	FieldMeta     map[string]any       `json:"_meta,omitempty"`
}

func (u ToolCallProgress) SessionUpdateKind() string { return "tool_call_update" }

// PlanEntry represents a single step in an agent plan.
type PlanEntry struct {
	Content   string         `json:"content"`
	Priority  string         `json:"priority,omitempty"`
	Status    string         `json:"status,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// AgentPlanUpdate updates the high-level plan or checklist.
type AgentPlanUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "plan"
	Entries       []PlanEntry    `json:"entries"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u AgentPlanUpdate) SessionUpdateKind() string { return "plan" }

// ConfigOptionUpdate updates session config options.
type ConfigOptionUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "config_option_update"
	ConfigOptions []ConfigOption `json:"configOptions"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u ConfigOptionUpdate) SessionUpdateKind() string { return "config_option_update" }

// SessionUpdateCompactionUpdate informs about context compaction.
type SessionUpdateCompactionUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"` // "compaction_update"
	CompactionID  string            `json:"compactionId"`
	Status        string            `json:"status"`
	Summary       []AnyContentBlock `json:"summary,omitempty"`
	FieldMeta     map[string]any    `json:"_meta,omitempty"`
}

func (u SessionUpdateCompactionUpdate) SessionUpdateKind() string { return "compaction_update" }

// SessionUpdateCompactionSummaryChunk streams a summary chunk during compaction.
type SessionUpdateCompactionSummaryChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "compaction_summary_chunk"
	CompactionID  string          `json:"compactionId"`
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u SessionUpdateCompactionSummaryChunk) SessionUpdateKind() string {
	return "compaction_summary_chunk"
}

// AvailableCommand describes a command available in the session.
type AvailableCommand struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// AvailableCommandsUpdate updates commands available in the session.
type AvailableCommandsUpdate struct {
	SessionUpdate     string             `json:"sessionUpdate"` // "available_commands_update"
	AvailableCommands []AvailableCommand `json:"availableCommands"`
	FieldMeta         map[string]any     `json:"_meta,omitempty"`
}

func (u AvailableCommandsUpdate) SessionUpdateKind() string { return "available_commands_update" }

// CurrentModeUpdate updates the active mode in the session.
type CurrentModeUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "current_mode_update"
	CurrentModeID string         `json:"currentModeId"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u CurrentModeUpdate) SessionUpdateKind() string { return "current_mode_update" }

// SessionInfoUpdate updates session metadata like title.
type SessionInfoUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "session_info_update"
	Title         string         `json:"title,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u SessionInfoUpdate) SessionUpdateKind() string { return "session_info_update" }

// UsageUpdate reports token or resource usage for the session.
type UsageUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "usage_update"
	Usage         map[string]any `json:"usage"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u UsageUpdate) SessionUpdateKind() string { return "usage_update" }

// SessionUpdateNotice sends a system or informational notice.
type SessionUpdateNotice struct {
	SessionUpdate string         `json:"sessionUpdate"` // "notice"
	Message       string         `json:"message"`
	Level         string         `json:"level,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u SessionUpdateNotice) SessionUpdateKind() string { return "notice" }

// UnmarshalSessionUpdate parses raw JSON into the appropriate SessionUpdate implementation.
func UnmarshalSessionUpdate(data []byte) (SessionUpdate, error) {
	var raw struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal session update kind: %w", err)
	}

	switch raw.SessionUpdate {
	case "agent_message_chunk":
		var u AgentMessageChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "agent_thought_chunk":
		var u AgentThoughtChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "user_message_chunk":
		var u UserMessageChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "tool_call":
		var u ToolCallStart
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "tool_call_update":
		var u ToolCallProgress
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "plan":
		var u AgentPlanUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "config_option_update":
		var u ConfigOptionUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "compaction_update":
		var u SessionUpdateCompactionUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "compaction_summary_chunk":
		var u SessionUpdateCompactionSummaryChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "available_commands_update":
		var u AvailableCommandsUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "current_mode_update":
		var u CurrentModeUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "session_info_update":
		var u SessionInfoUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "usage_update":
		var u UsageUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "notice":
		var u SessionUpdateNotice
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	default:
		return nil, fmt.Errorf("unknown session update kind: %q", raw.SessionUpdate)
	}
}

// AnySessionUpdate unmarshals into a concrete SessionUpdate.
type AnySessionUpdate struct {
	Update SessionUpdate
}

func (a *AnySessionUpdate) UnmarshalJSON(data []byte) error {
	u, err := UnmarshalSessionUpdate(data)
	if err != nil {
		return err
	}
	a.Update = u
	return nil
}

func (a AnySessionUpdate) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Update)
}

// SessionNotification is the full payload for the "session/update" notification.
type SessionNotification struct {
	SessionID string           `json:"sessionId"`
	Update    AnySessionUpdate `json:"update"`
	FieldMeta map[string]any   `json:"_meta,omitempty"`
}
