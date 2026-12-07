package harness

import (
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

// EventKind identifies a live lifecycle event emitted by Engine.
type EventKind string

const (
	EventModelCall       EventKind = "model_call"
	EventTextDelta       EventKind = "text"
	EventThoughtDelta    EventKind = "reasoning"
	EventToolStart       EventKind = "tool_start"
	EventToolOutput      EventKind = "tool_output"
	EventToolEnd         EventKind = "tool_end"
	EventTranscriptEdit  EventKind = "transcript_edit"
	EventTranscriptError EventKind = "transcript_revert"
	EventTurnEnd         EventKind = "turn_end"
)

// StopReason describes why a turn ended.
type StopReason string

const (
	StopReasonEndTurn     StopReason = "end_turn"
	StopReasonCancelled   StopReason = "cancelled"
	StopReasonMaxTurns    StopReason = "max_turns"
	StopReasonMaxCost     StopReason = "max_cost"
	StopReasonRefusal     StopReason = "refusal"
	StopReasonContextFull StopReason = "context_full"
)

// Event is a structured runtime event delivered to observers (CLI, ACP bridge, TUI).
type Event struct {
	Kind        EventKind
	Turn        int
	Delta       string
	ToolCallID  string
	ToolName    string
	ToolArgs    map[string]any
	Description string
	Output      string
	ExitCode    int
	Duration    time.Duration
	TimedOut    bool
	OK          bool
	StopReason  StopReason
	Summary     string
	EditReport  *session.EditReport
}

// EventSink receives live events from an Engine.
type EventSink func(Event)

// TurnResult summarizes the outcome of Engine.RunTurn.
type TurnResult struct {
	StopReason StopReason
	Summary    string
	TurnsUsed  int
	CostUSD    float64
}
