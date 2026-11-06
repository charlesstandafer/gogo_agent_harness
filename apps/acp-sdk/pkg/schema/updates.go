package schema

import (
	"encoding/json"
	"errors"
	"fmt"
)

// SessionUpdate is the interface implemented by all session update types.
type SessionUpdate interface {
	SessionUpdateKind() string
}

// UserMessageChunk delivers a chunk of user input.
type UserMessageChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "user_message_chunk"
	MessageID     string          `json:"messageId,omitempty"`
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u UserMessageChunk) SessionUpdateKind() string { return "user_message_chunk" }

func (u UserMessageChunk) MarshalJSON() ([]byte, error) {
	type Alias UserMessageChunk
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "user_message_chunk"
	}
	return json.Marshal(a)
}

// UserMessageUpdate represents a user message upsert.
type UserMessageUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"` // "user_message"
	MessageID     string            `json:"messageId"`
	Content       []AnyContentBlock `json:"content,omitempty"`
	FieldMeta     map[string]any    `json:"_meta,omitempty"`
}

func (u UserMessageUpdate) SessionUpdateKind() string { return "user_message" }

func (u UserMessageUpdate) MarshalJSON() ([]byte, error) {
	type Alias UserMessageUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "user_message"
	}
	return json.Marshal(a)
}

// AgentMessageChunk delivers a chunk of text or other content from the agent.
type AgentMessageChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "agent_message_chunk"
	MessageID     string          `json:"messageId,omitempty"`
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u AgentMessageChunk) SessionUpdateKind() string { return "agent_message_chunk" }

func (u AgentMessageChunk) MarshalJSON() ([]byte, error) {
	type Alias AgentMessageChunk
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "agent_message_chunk"
	}
	return json.Marshal(a)
}

// AgentMessageUpdate represents an agent message upsert.
type AgentMessageUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"` // "agent_message"
	MessageID     string            `json:"messageId"`
	Content       []AnyContentBlock `json:"content,omitempty"`
	FieldMeta     map[string]any    `json:"_meta,omitempty"`
}

func (u AgentMessageUpdate) SessionUpdateKind() string { return "agent_message" }

func (u AgentMessageUpdate) MarshalJSON() ([]byte, error) {
	type Alias AgentMessageUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "agent_message"
	}
	return json.Marshal(a)
}

// AgentThoughtChunk delivers a chunk of internal reasoning/thought from the agent.
type AgentThoughtChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "agent_thought_chunk"
	MessageID     string          `json:"messageId,omitempty"`
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u AgentThoughtChunk) SessionUpdateKind() string { return "agent_thought_chunk" }

func (u AgentThoughtChunk) MarshalJSON() ([]byte, error) {
	type Alias AgentThoughtChunk
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "agent_thought_chunk"
	}
	return json.Marshal(a)
}

// AgentThoughtUpdate represents an agent thought or reasoning message upsert.
type AgentThoughtUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"` // "agent_thought"
	MessageID     string            `json:"messageId"`
	Content       []AnyContentBlock `json:"content,omitempty"`
	FieldMeta     map[string]any    `json:"_meta,omitempty"`
}

func (u AgentThoughtUpdate) SessionUpdateKind() string { return "agent_thought" }

func (u AgentThoughtUpdate) MarshalJSON() ([]byte, error) {
	type Alias AgentThoughtUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "agent_thought"
	}
	return json.Marshal(a)
}

// SessionState represents the lifecycle state of foreground work.
type SessionState string

const (
	SessionStateRunning        SessionState = "running"
	SessionStateIdle           SessionState = "idle"
	SessionStateRequiresAction SessionState = "requires_action"
)

// StateUpdate reports foreground execution state changes.
type StateUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "state_update"
	State         SessionState   `json:"state"`         // "running" | "idle" | "requires_action"
	StopReason    *StopReason    `json:"stopReason,omitempty"`
	Usage         *Usage         `json:"usage,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u StateUpdate) SessionUpdateKind() string { return "state_update" }

func (u StateUpdate) MarshalJSON() ([]byte, error) {
	type Alias StateUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "state_update"
	}
	return json.Marshal(a)
}

// NewRunningStateUpdate creates a StateUpdate with state "running".
func NewRunningStateUpdate() StateUpdate {
	return StateUpdate{
		SessionUpdate: "state_update",
		State:         SessionStateRunning,
	}
}

// NewIdleStateUpdate creates a StateUpdate with state "idle" and the given stopReason.
func NewIdleStateUpdate(stopReason StopReason) StateUpdate {
	sr := stopReason
	return StateUpdate{
		SessionUpdate: "state_update",
		State:         SessionStateIdle,
		StopReason:    &sr,
	}
}

// NewRequiresActionStateUpdate creates a StateUpdate with state "requires_action".
func NewRequiresActionStateUpdate() StateUpdate {
	return StateUpdate{
		SessionUpdate: "state_update",
		State:         SessionStateRequiresAction,
	}
}

// ToolCallContentChunkUpdate delivers a chunk of content produced by an in-progress tool call.
type ToolCallContentChunkUpdate struct {
	SessionUpdate string             `json:"sessionUpdate"` // "tool_call_content_chunk"
	ToolCallID    string             `json:"toolCallId"`
	Content       AnyToolCallContent `json:"content"`
	FieldMeta     map[string]any     `json:"_meta,omitempty"`
}

func (u ToolCallContentChunkUpdate) SessionUpdateKind() string { return "tool_call_content_chunk" }

func (u ToolCallContentChunkUpdate) MarshalJSON() ([]byte, error) {
	type Alias ToolCallContentChunkUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "tool_call_content_chunk"
	}
	return json.Marshal(a)
}

// ToolCallProgress represents an update to an ongoing tool call.
type ToolCallProgress struct {
	SessionUpdate string               `json:"sessionUpdate"` // "tool_call_update"
	ToolCallID    string               `json:"toolCallId"`
	Name          string               `json:"name,omitempty"`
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

func (u ToolCallProgress) MarshalJSON() ([]byte, error) {
	type Alias ToolCallProgress
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "tool_call_update"
	}
	return json.Marshal(a)
}

// ToolCallUpdate and SessionToolCallUpdate are aliases for ToolCallProgress matching v2 naming.
type ToolCallUpdate = ToolCallProgress
type SessionToolCallUpdate = ToolCallProgress

// ToolCallStart represents the initial invocation of a tool call (legacy v1 discriminator).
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

func (u ToolCallStart) MarshalJSON() ([]byte, error) {
	type Alias ToolCallStart
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "tool_call"
	}
	return json.Marshal(a)
}

// TerminalExitStatus carries exit code and optional termination signal for a terminal.
type TerminalExitStatus struct {
	ExitCode  int            `json:"exitCode"`
	Signal    string         `json:"signal,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// TerminalUpdate represents an authoritative update for an agent-owned terminal.
type TerminalUpdate struct {
	SessionUpdate string              `json:"sessionUpdate"` // "terminal_update"
	TerminalID    string              `json:"terminalId"`
	Command       string              `json:"command,omitempty"`
	Cwd           string              `json:"cwd,omitempty"`
	Output        string              `json:"output,omitempty"`
	ExitStatus    *TerminalExitStatus `json:"exitStatus,omitempty"`
	FieldMeta     map[string]any      `json:"_meta,omitempty"`
}

func (u TerminalUpdate) SessionUpdateKind() string { return "terminal_update" }

func (u TerminalUpdate) MarshalJSON() ([]byte, error) {
	type Alias TerminalUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "terminal_update"
	}
	return json.Marshal(a)
}

// SessionTerminalUpdate is an alias for TerminalUpdate matching v2 naming.
type SessionTerminalUpdate = TerminalUpdate

// TerminalOutputChunk carries streamed output bytes from an agent terminal.
type TerminalOutputChunk struct {
	SessionUpdate string         `json:"sessionUpdate"` // "terminal_output_chunk"
	TerminalID    string         `json:"terminalId"`
	Data          string         `json:"data"` // base64-encoded bytes
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u TerminalOutputChunk) SessionUpdateKind() string { return "terminal_output_chunk" }

func (u TerminalOutputChunk) MarshalJSON() ([]byte, error) {
	type Alias TerminalOutputChunk
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "terminal_output_chunk"
	}
	return json.Marshal(a)
}

// SessionTerminalOutputChunk is an alias for TerminalOutputChunk matching v2 naming.
type SessionTerminalOutputChunk = TerminalOutputChunk

// PlanEntry represents a single step or goal in an agent plan.
type PlanEntry struct {
	Content   string         `json:"content"`
	Priority  string         `json:"priority,omitempty"`
	Status    string         `json:"status,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// PlanUpdate updates the plan content for a session in ACP v2.
type PlanUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "plan_update"
	Plan          any            `json:"plan"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u PlanUpdate) SessionUpdateKind() string { return "plan_update" }

func (u PlanUpdate) MarshalJSON() ([]byte, error) {
	type Alias PlanUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "plan_update"
	}
	return json.Marshal(a)
}

// SessionPlanUpdate is an alias for PlanUpdate matching v2 naming.
type SessionPlanUpdate = PlanUpdate

// PlanRemovedUpdate signals the removal of a plan in ACP v2.
type PlanRemovedUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "plan_removed"
	PlanID        string         `json:"planId"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u PlanRemovedUpdate) SessionUpdateKind() string { return "plan_removed" }

func (u PlanRemovedUpdate) MarshalJSON() ([]byte, error) {
	type Alias PlanRemovedUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "plan_removed"
	}
	return json.Marshal(a)
}

// AgentPlanUpdate updates the high-level plan or checklist (legacy v1 discriminator).
type AgentPlanUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "plan"
	Entries       []PlanEntry    `json:"entries"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u AgentPlanUpdate) SessionUpdateKind() string { return "plan" }

func (u AgentPlanUpdate) MarshalJSON() ([]byte, error) {
	type Alias AgentPlanUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "plan"
	}
	return json.Marshal(a)
}

// ConfigOptionUpdate updates session config options.
type ConfigOptionUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "config_option_update"
	ConfigOptions []ConfigOption `json:"configOptions"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u ConfigOptionUpdate) SessionUpdateKind() string { return "config_option_update" }

func (u ConfigOptionUpdate) MarshalJSON() ([]byte, error) {
	type Alias ConfigOptionUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "config_option_update"
	}
	return json.Marshal(a)
}

// SessionInfoUpdate updates session metadata such as dynamic title or timestamp.
type SessionInfoUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "session_info_update"
	Title         *string        `json:"title,omitempty"`
	UpdatedAt     *string        `json:"updatedAt,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u SessionInfoUpdate) SessionUpdateKind() string { return "session_info_update" }

func (u SessionInfoUpdate) MarshalJSON() ([]byte, error) {
	type Alias SessionInfoUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "session_info_update"
	}
	return json.Marshal(a)
}

// Cost describes cumulative session cost and currency.
type Cost struct {
	Amount    float64        `json:"amount"`
	Currency  string         `json:"currency"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// Usage reports token usage metrics for the session.
type Usage struct {
	TotalTokens       uint64         `json:"totalTokens"`
	InputTokens       uint64         `json:"inputTokens"`
	OutputTokens      uint64         `json:"outputTokens"`
	ThoughtTokens     *uint64        `json:"thoughtTokens,omitempty"`
	CachedReadTokens  *uint64        `json:"cachedReadTokens,omitempty"`
	CachedWriteTokens *uint64        `json:"cachedWriteTokens,omitempty"`
	FieldMeta         map[string]any `json:"_meta,omitempty"`
}

// UsageUpdate reports context window and token/cost usage for the session.
type UsageUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "usage_update"
	Used          uint64         `json:"used"`
	Size          uint64         `json:"size"`
	Cost          *Cost          `json:"cost,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u UsageUpdate) SessionUpdateKind() string { return "usage_update" }

func (u UsageUpdate) MarshalJSON() ([]byte, error) {
	type Alias UsageUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "usage_update"
	}
	return json.Marshal(a)
}

// SessionNotice sends advisory live information to the user.
type SessionNotice struct {
	SessionUpdate string         `json:"sessionUpdate"` // "notice"
	Severity      string         `json:"severity"`      // e.g. "info", "warning", "error"
	Title         string         `json:"title"`
	Description   string         `json:"description,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u SessionNotice) SessionUpdateKind() string { return "notice" }

func (u SessionNotice) MarshalJSON() ([]byte, error) {
	type Alias SessionNotice
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "notice"
	}
	return json.Marshal(a)
}

// SessionUpdateNotice is an alias for SessionNotice for backward compatibility.
type SessionUpdateNotice = SessionNotice

// SessionCompactionUpdate informs about context compaction events.
type SessionCompactionUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"` // "compaction_update"
	CompactionID  string            `json:"compactionId"`
	Status        string            `json:"status"`
	Summary       []AnyContentBlock `json:"summary,omitempty"`
	Error         string            `json:"error,omitempty"`
	FieldMeta     map[string]any    `json:"_meta,omitempty"`
}

func (u SessionCompactionUpdate) SessionUpdateKind() string { return "compaction_update" }

func (u SessionCompactionUpdate) MarshalJSON() ([]byte, error) {
	type Alias SessionCompactionUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "compaction_update"
	}
	return json.Marshal(a)
}

// SessionUpdateCompactionUpdate is an alias for SessionCompactionUpdate for backward compatibility.
type SessionUpdateCompactionUpdate = SessionCompactionUpdate

// SessionCompactionSummaryChunk streams a summary chunk during compaction.
type SessionCompactionSummaryChunk struct {
	SessionUpdate string          `json:"sessionUpdate"` // "compaction_summary_chunk"
	CompactionID  string          `json:"compactionId"`
	Content       AnyContentBlock `json:"content"`
	FieldMeta     map[string]any  `json:"_meta,omitempty"`
}

func (u SessionCompactionSummaryChunk) SessionUpdateKind() string {
	return "compaction_summary_chunk"
}

func (u SessionCompactionSummaryChunk) MarshalJSON() ([]byte, error) {
	type Alias SessionCompactionSummaryChunk
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "compaction_summary_chunk"
	}
	return json.Marshal(a)
}

// SessionUpdateCompactionSummaryChunk is an alias for SessionCompactionSummaryChunk for backward compatibility.
type SessionUpdateCompactionSummaryChunk = SessionCompactionSummaryChunk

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

func (u AvailableCommandsUpdate) MarshalJSON() ([]byte, error) {
	type Alias AvailableCommandsUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "available_commands_update"
	}
	return json.Marshal(a)
}

// CurrentModeUpdate updates the active mode in the session (legacy v1).
type CurrentModeUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"` // "current_mode_update"
	CurrentModeID string         `json:"currentModeId"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

func (u CurrentModeUpdate) SessionUpdateKind() string { return "current_mode_update" }

func (u CurrentModeUpdate) MarshalJSON() ([]byte, error) {
	type Alias CurrentModeUpdate
	a := Alias(u)
	if a.SessionUpdate == "" {
		a.SessionUpdate = "current_mode_update"
	}
	return json.Marshal(a)
}

// OtherSessionUpdate implements the ACP open union fallback, preserving unknown future or vendor updates.
type OtherSessionUpdate struct {
	SessionUpdate string         `json:"sessionUpdate"`
	Raw           map[string]any `json:"-"`
}

func (u OtherSessionUpdate) SessionUpdateKind() string { return u.SessionUpdate }

func (u OtherSessionUpdate) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(u.Raw)+1)
	for k, v := range u.Raw {
		out[k] = v
	}
	out["sessionUpdate"] = u.SessionUpdate
	return json.Marshal(out)
}

func (u *OtherSessionUpdate) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if kind, ok := m["sessionUpdate"].(string); ok {
		u.SessionUpdate = kind
	}
	delete(m, "sessionUpdate")
	u.Raw = m
	return nil
}

// UnmarshalSessionUpdate parses raw JSON into the appropriate SessionUpdate implementation.
func UnmarshalSessionUpdate(data []byte) (SessionUpdate, error) {
	var raw struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal session update kind: %w", err)
	}

	if raw.SessionUpdate == "" {
		return nil, errors.New("missing sessionUpdate discriminator")
	}

	switch raw.SessionUpdate {
	case "user_message_chunk":
		var u UserMessageChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "user_message":
		var u UserMessageUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "agent_message_chunk":
		var u AgentMessageChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "agent_message":
		var u AgentMessageUpdate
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
	case "agent_thought":
		var u AgentThoughtUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "state_update":
		var u StateUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "tool_call_content_chunk":
		var u ToolCallContentChunkUpdate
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
	case "tool_call":
		var u ToolCallStart
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "terminal_update":
		var u TerminalUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "terminal_output_chunk":
		var u TerminalOutputChunk
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "plan_update":
		var u PlanUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "plan_removed":
		var u PlanRemovedUpdate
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
	case "available_commands_update":
		var u AvailableCommandsUpdate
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
		var u SessionNotice
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "compaction_update":
		var u SessionCompactionUpdate
		if err := json.Unmarshal(data, &u); err != nil {
			return nil, err
		}
		return u, nil
	case "compaction_summary_chunk":
		var u SessionCompactionSummaryChunk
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
	default:
		var other OtherSessionUpdate
		if err := json.Unmarshal(data, &other); err != nil {
			return nil, fmt.Errorf("unmarshal unknown session update: %w", err)
		}
		return other, nil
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

// UpdateSessionNotification is the full payload for the "session/update" notification.
type UpdateSessionNotification struct {
	SessionID string           `json:"sessionId"`
	Update    AnySessionUpdate `json:"update"`
	FieldMeta map[string]any   `json:"_meta,omitempty"`
}

// SessionNotification is an alias for UpdateSessionNotification.
type SessionNotification = UpdateSessionNotification
