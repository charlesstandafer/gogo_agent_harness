package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/user"
	"sync"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/provider"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/shell"
)

// PermissionCheck optionally gates bash tool execution (used only when an ACP
// host explicitly enables permission prompts; nil means autonomous execution).
type PermissionCheck func(ctx context.Context, toolCallID, command, description string) (allowed bool, err error)

// Option configures an Engine.
type Option func(*Engine)

// WithEventSink attaches a live event listener to the Engine.
func WithEventSink(sink EventSink) Option {
	return func(e *Engine) {
		if sink != nil {
			e.sinks = append(e.sinks, sink)
		}
	}
}

// WithPermissionCheck sets an optional pre-execution permission gate for bash calls.
func WithPermissionCheck(fn PermissionCheck) Option {
	return func(e *Engine) {
		e.permCheck = fn
	}
}

// WithExtraEnv appends additional KEY=VALUE environment variables to bash calls
// (e.g. GOGO_MCP_SOCK for the private Unix-socket MCP proxy).
func WithExtraEnv(env ...string) Option {
	return func(e *Engine) {
		e.extraEnv = append(e.extraEnv, env...)
	}
}

// WithExecutor overrides the default shell.Executor.
func WithExecutor(exec *shell.Executor) Option {
	return func(e *Engine) {
		if exec != nil {
			e.exec = exec
		}
	}
}

// WithUser overrides the username reported in the bash tool specification.
func WithUser(u string) Option {
	return func(e *Engine) {
		if u != "" {
			e.runUser = u
		}
	}
}

// WithHomeDir sets the user home directory searched for AGENTS.md, skills/,
// and commands/. Leave unset to omit user-global instructions and skills.
func WithHomeDir(dir string) Option {
	return func(e *Engine) {
		e.homeDir = dir
	}
}

// WithMCPServerNames records MCP server names advertised in the first-message
// <context> block so the model can invoke them via `noharness mcp` in bash.
func WithMCPServerNames(names ...string) Option {
	return func(e *Engine) {
		if len(names) == 0 {
			return
		}
		cp := make([]string, len(names))
		copy(cp, names)
		e.mcpServers = cp
	}
}

// Engine runs the minimal no-harness ReAct loop over a persistent Session.
type Engine struct {
	sess       *session.Session
	prov       provider.Provider
	exec       *shell.Executor
	meter      *meter.Meter
	prompt     string
	runUser    string
	homeDir    string
	mcpServers []string
	extraEnv   []string
	permCheck  PermissionCheck

	mu      sync.Mutex
	sinks   []EventSink
	pending []string
	notes   []string
	callSeq int
}

// NewEngine constructs an Engine bound to sess and prov.
func NewEngine(sess *session.Session, prov provider.Provider, opts ...Option) (*Engine, error) {
	if sess == nil {
		return nil, errors.New("session must not be nil")
	}
	if prov == nil {
		return nil, errors.New("provider must not be nil")
	}

	username := "user"
	if cur, err := user.Current(); err == nil && cur.Username != "" {
		username = cur.Username
	}

	timeout := time.Duration(sess.Config.BashTimeoutSeconds) * time.Second
	e := &Engine{
		sess: sess,
		prov: prov,
		exec: shell.NewExecutor(timeout),
		meter: meter.NewFromSnapshot(meter.Snapshot{
			Turn:              sess.Meta.Turn,
			InputTokens:       sess.Meta.InputTokens,
			CachedInputTokens: sess.Meta.CachedInputTokens,
			OutputTokens:      sess.Meta.OutputTokens,
			LastContextTokens: sess.Meta.LastContextTokens,
			CostUSD:           sess.Meta.CostUSD,
		}),
		prompt:  RenderPrompt(sess.Transcript.Path()),
		runUser: username,
	}
	for _, opt := range opts {
		opt(e)
	}
	if err := sess.WritePrompt(e.prompt); err != nil {
		return nil, fmt.Errorf("write session prompt: %w", err)
	}
	return e, nil
}

// Session returns the underlying persistent Session.
func (e *Engine) Session() *session.Session { return e.sess }

// SetProvider hot-swaps the active Provider (e.g. via ACP providers/set).
func (e *Engine) SetProvider(p provider.Provider) {
	if p == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.prov = p
}

// AddEventSink registers an additional live EventSink.
func (e *Engine) AddEventSink(sink EventSink) {
	if sink == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sinks = append(e.sinks, sink)
}

// QueueMessage enqueues a steering message to be delivered before the next model call.
func (e *Engine) QueueMessage(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pending = append(e.pending, text)
}

func (e *Engine) emit(ev Event) {
	e.mu.Lock()
	sinks := make([]EventSink, len(e.sinks))
	copy(sinks, e.sinks)
	e.mu.Unlock()
	for _, s := range sinks {
		s(ev)
	}
}

func (e *Engine) currentProvider() provider.Provider {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.prov
}

func (e *Engine) drainPending() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.pending) == 0 {
		return nil
	}
	out := make([]string, len(e.pending))
	copy(out, e.pending)
	e.pending = e.pending[:0]
	return out
}

func (e *Engine) flushNotes() {
	if len(e.notes) == 0 {
		return
	}
	for _, n := range e.notes {
		e.sess.Transcript.Append(session.Item{
			"role":    "user",
			"content": n,
		})
	}
	e.notes = e.notes[:0]
}

// RunTurn executes a complete user turn until the model replies without tool
// calls or hits a stop condition (cancellation, max turns, max cost, refusal).
func (e *Engine) RunTurn(ctx context.Context, userText string) (TurnResult, error) {
	if userText != "" {
		effectiveText := userText
		if expanded, ok := session.ExpandCommand(
			e.homeDir,
			e.sess.Config.Workdir,
			userText,
			e.sess.Config.ProjectInstructions,
			nil,
		); ok {
			effectiveText = expanded
		}

		content := effectiveText
		if len(e.sess.Transcript.Items()) == 0 {
			ctxBlock := session.BuildContextBlock(session.ContextOptions{
				HomeDir:        e.homeDir,
				Workdir:        e.sess.Config.Workdir,
				IncludeProject: e.sess.Config.ProjectInstructions,
				MCPServerNames: e.mcpServers,
			})
			content = ctxBlock + effectiveText
		}

		e.sess.Transcript.Append(session.Item{
			"role":    "user",
			"content": content,
		})
		_ = e.sess.AppendJournal("user", map[string]any{"text": userText})
		if err := e.sess.Transcript.Save(true); err != nil {
			return TurnResult{}, err
		}
	}

	startTurn := e.sess.Meta.Turn
	tools := []map[string]any{shell.ToolSpec(e.runUser)}

	for {
		turnsUsed := e.sess.Meta.Turn - startTurn
		if e.sess.Config.MaxTurns > 0 && turnsUsed >= e.sess.Config.MaxTurns {
			return e.finish(StopReasonMaxTurns, fmt.Sprintf("max_turns=%d reached", e.sess.Config.MaxTurns), turnsUsed), nil
		}
		if e.sess.Config.MaxCostUSD != nil && e.meter.CostUSD() >= *e.sess.Config.MaxCostUSD {
			return e.finish(StopReasonMaxCost, fmt.Sprintf("max_cost_usd=%.4f reached", *e.sess.Config.MaxCostUSD), turnsUsed), nil
		}
		if ctx.Err() != nil {
			return e.finish(StopReasonCancelled, "cancelled", turnsUsed), nil
		}

		e.adoptTranscriptEdit()
		for _, queued := range e.drainPending() {
			e.sess.Transcript.Append(session.Item{"role": "user", "content": queued})
			_ = e.sess.AppendJournal("user", map[string]any{"text": queued, "queued": true})
		}
		e.flushNotes()

		e.sess.Meta.Turn++
		turnNum := e.sess.Meta.Turn
		e.emit(Event{Kind: EventModelCall, Turn: turnNum})

		resp, err := e.currentProvider().Generate(ctx, provider.Request{
			Model:           e.sess.Config.Model,
			SystemPrompt:    e.prompt,
			Items:           e.sess.Transcript.Items(),
			Tools:           tools,
			ReasoningEffort: e.sess.Config.ReasoningEffort,
		}, func(d provider.Delta) {
			switch d.Kind {
			case provider.DeltaText:
				e.emit(Event{Kind: EventTextDelta, Turn: turnNum, Delta: d.Text})
			case provider.DeltaThought:
				e.emit(Event{Kind: EventThoughtDelta, Turn: turnNum, Delta: d.Text})
			}
		})
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return e.finish(StopReasonCancelled, "cancelled", e.sess.Meta.Turn-startTurn), nil
			}
			var apiErr *provider.APIError
			if errors.As(err, &apiErr) {
				if apiErr.IsContextOverflow() {
					return e.finish(StopReasonContextFull, apiErr.Error(), e.sess.Meta.Turn-startTurn), nil
				}
				if e.sess.Transcript.EditPending() && apiErr.RejectsTranscriptEdit() {
					restored, rerr := e.sess.Transcript.RestoreLastGood()
					if rerr == nil && restored {
						note := fmt.Sprintf("[harness] the API rejected your edited transcript (HTTP %d); the last accepted transcript was restored. Error: %s", apiErr.StatusCode, apiErr.Body)
						e.notes = append(e.notes, note)
						_ = e.sess.AppendJournal("transcript_revert", map[string]any{"error": apiErr.Body})
						e.emit(Event{Kind: EventTranscriptError, Turn: turnNum, Summary: note})
						continue
					}
				}
			}
			return TurnResult{TurnsUsed: e.sess.Meta.Turn - startTurn, CostUSD: e.meter.CostUSD()}, err
		}

		e.sess.Transcript.MarkAccepted()
		e.meter.Record(e.sess.Config.Model, resp.Usage)
		e.syncMetaFromMeter(resp.Usage)

		if resp.Thought != "" {
			_ = e.sess.AppendJournal("reasoning", map[string]any{"text": resp.Thought})
		}
		if resp.Refusal != "" {
			_ = e.sess.AppendJournal("refusal", map[string]any{"text": resp.Refusal})
			return e.finish(StopReasonRefusal, resp.Refusal, e.sess.Meta.Turn-startTurn), nil
		}

		e.appendAssistantItem(resp)
		if resp.Text != "" {
			_ = e.sess.AppendJournal("assistant", map[string]any{"text": resp.Text})
		}

		if len(resp.ToolCalls) == 0 {
			if e.sess.Config.StatusLine {
				e.sess.Transcript.Append(session.Item{
					"role":    "user",
					"content": e.meter.StatusLine(e.sess.Config.ContextWindow),
				})
			}
			_ = e.sess.Transcript.Save(true)
			_ = e.sess.SaveMeta()
			return e.finish(StopReasonEndTurn, resp.Text, e.sess.Meta.Turn-startTurn), nil
		}

		if err := e.sess.Transcript.Save(true); err != nil {
			return TurnResult{}, err
		}

		for _, tc := range resp.ToolCalls {
			if ctx.Err() != nil {
				return e.finish(StopReasonCancelled, "cancelled", e.sess.Meta.Turn-startTurn), nil
			}
			e.runToolCall(ctx, turnNum, tc)
			// Adopt any mid-turn edit to transcript.json before the framework
			// rewrites the file at the end of the turn (FreeHand parity).
			e.adoptTranscriptEdit()
		}

		if e.sess.Config.StatusLine {
			e.sess.Transcript.Append(session.Item{
				"role":    "user",
				"content": e.meter.StatusLine(e.sess.Config.ContextWindow),
			})
		}
		if err := e.sess.Transcript.Save(false); err != nil {
			return TurnResult{}, err
		}
		_ = e.sess.SaveMeta()
	}
}

func (e *Engine) adoptTranscriptEdit() {
	report, adopted, err := e.sess.Transcript.LoadIfEdited()
	if err != nil {
		e.notes = append(e.notes, fmt.Sprintf("[harness] transcript.json was edited but could not be loaded (%v); the previous transcript is used.", err))
		return
	}
	if !adopted {
		return
	}
	e.sess.Meta.TranscriptEdits++
	kept := ""
	if report.TailKept > 0 {
		kept = fmt.Sprintf("; the %d items of the current turn were appended after them", report.TailKept)
	}
	e.notes = append(e.notes, fmt.Sprintf("[harness] loaded your edited transcript.json (%d -> %d items%s).", report.ItemsBefore, report.ItemsAfter, kept))
	_ = e.sess.AppendJournal("transcript_edit", map[string]any{
		"items_before": report.ItemsBefore,
		"items_after":  report.ItemsAfter,
		"tail":         report.TailKept,
	})
	e.emit(Event{Kind: EventTranscriptEdit, Turn: e.sess.Meta.Turn, EditReport: report})
}

func (e *Engine) appendAssistantItem(resp *provider.Response) {
	item := session.Item{
		"role":    "assistant",
		"content": resp.Text,
	}
	if len(resp.ToolCalls) > 0 {
		tcs := make([]map[string]any, 0, len(resp.ToolCalls))
		for _, tc := range resp.ToolCalls {
			tcs = append(tcs, map[string]any{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": string(tc.Arguments),
				},
			})
		}
		item["tool_calls"] = tcs
	}
	e.sess.Transcript.Append(item)
}

func (e *Engine) runToolCall(ctx context.Context, turnNum int, tc provider.ToolCall) {
	callID := tc.ID
	if callID == "" {
		e.callSeq++
		callID = fmt.Sprintf("call_%d", e.callSeq)
	}
	if tc.Name != "bash" {
		msg := fmt.Sprintf("[harness] unknown tool %q; only bash is available", tc.Name)
		e.sess.Transcript.Append(session.Item{
			"role":         "tool",
			"tool_call_id": callID,
			"content":      msg,
		})
		return
	}

	var args struct {
		Command     string `json:"command"`
		Description string `json:"description"`
		TimeoutS    int    `json:"timeout_s"`
	}
	rawMap := map[string]any{}
	_ = json.Unmarshal(tc.Arguments, &rawMap)
	if err := json.Unmarshal(tc.Arguments, &args); err != nil || args.Command == "" {
		msg := fmt.Sprintf("[harness] invalid bash arguments: %v", err)
		e.sess.Transcript.Append(session.Item{
			"role":         "tool",
			"tool_call_id": callID,
			"content":      msg,
		})
		return
	}

	e.emit(Event{
		Kind:        EventToolStart,
		Turn:        turnNum,
		ToolCallID:  callID,
		ToolName:    "bash",
		ToolArgs:    rawMap,
		Description: args.Description,
	})

	if e.permCheck != nil {
		allowed, err := e.permCheck(ctx, callID, args.Command, args.Description)
		if err != nil || !allowed {
			msg := "[harness] command denied by user permission policy"
			if err != nil {
				msg = fmt.Sprintf("[harness] permission check error: %v", err)
			}
			e.emit(Event{Kind: EventToolEnd, Turn: turnNum, ToolCallID: callID, ToolName: "bash", Output: msg, OK: false})
			e.sess.Transcript.Append(session.Item{"role": "tool", "tool_call_id": callID, "content": msg})
			return
		}
	}

	e.callSeq++
	outPath := e.sess.OutputPath(e.callSeq)
	timeout := time.Duration(args.TimeoutS) * time.Second
	if timeout <= 0 {
		timeout = time.Duration(e.sess.Config.BashTimeoutSeconds) * time.Second
	}

	res, err := e.exec.Run(ctx, shell.Request{
		Command:     args.Command,
		Description: args.Description,
		Workdir:     e.sess.Config.Workdir,
		Timeout:     timeout,
		Env:         e.extraEnv,
		OutputPath:  outPath,
		OnOutput: func(chunk string) {
			e.emit(Event{Kind: EventToolOutput, Turn: turnNum, ToolCallID: callID, ToolName: "bash", Delta: chunk})
		},
	})
	if err != nil {
		errText := fmt.Sprintf("[harness] bash execution error: %v", err)
		e.emit(Event{Kind: EventToolEnd, Turn: turnNum, ToolCallID: callID, ToolName: "bash", Output: errText, OK: false})
		e.sess.Transcript.Append(session.Item{"role": "tool", "tool_call_id": callID, "content": errText})
		return
	}

	truncated := session.TruncateMiddle(res.Output, e.sess.Config.ToolOutputMaxChars, outPath)
	formatted := res.FormatToolOutput(truncated)
	_ = e.sess.AppendJournal("tool", map[string]any{
		"name":        "bash",
		"description": args.Description,
		"command":     args.Command,
		"exit_code":   res.ExitCode,
		"ok":          res.OK(),
	})
	e.emit(Event{
		Kind:        EventToolEnd,
		Turn:        turnNum,
		ToolCallID:  callID,
		ToolName:    "bash",
		Description: args.Description,
		Output:      formatted,
		ExitCode:    res.ExitCode,
		Duration:    res.Duration,
		TimedOut:    res.TimedOut,
		OK:          res.OK(),
	})
	e.sess.Transcript.Append(session.Item{
		"role":         "tool",
		"tool_call_id": callID,
		"content":      formatted,
	})
}

func (e *Engine) syncMetaFromMeter(u meter.Usage) {
	e.sess.Meta.InputTokens += u.InputTokens
	e.sess.Meta.CachedInputTokens += u.CachedInputTokens
	e.sess.Meta.OutputTokens += u.OutputTokens
	e.sess.Meta.LastContextTokens = e.meter.LastContextTokens()
	e.sess.Meta.CostUSD = e.meter.CostUSD()
}

func (e *Engine) finish(reason StopReason, summary string, turnsUsed int) TurnResult {
	e.emit(Event{
		Kind:       EventTurnEnd,
		Turn:       e.sess.Meta.Turn,
		StopReason: reason,
		Summary:    summary,
	})
	return TurnResult{
		StopReason: reason,
		Summary:    summary,
		TurnsUsed:  turnsUsed,
		CostUSD:    e.meter.CostUSD(),
	}
}
