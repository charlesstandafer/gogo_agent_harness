package harness_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/harness"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/provider"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

func TestEngineBashLoopAndMeter(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	sess, err := store.Create(session.DefaultConfig(t.TempDir()))
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	fake := provider.NewFakeProvider(
		provider.ScriptedTurn{
			Deltas: []provider.Delta{{Kind: provider.DeltaThought, Text: "let me check"}},
			Response: &provider.Response{
				Thought: "let me check",
				ToolCalls: []provider.ToolCall{{
					ID:        "tc_1",
					Name:      "bash",
					Arguments: json.RawMessage(`{"command":"echo 42","description":"Print 42"}`),
				}},
				Usage: meter.Usage{InputTokens: 500, OutputTokens: 50},
			},
		},
		provider.ScriptedTurn{
			Deltas: []provider.Delta{{Kind: provider.DeltaText, Text: "The answer is 42."}},
			Response: &provider.Response{
				Text:  "The answer is 42.",
				Usage: meter.Usage{InputTokens: 600, CachedInputTokens: 400, OutputTokens: 20},
			},
		},
	)

	var seenKinds []harness.EventKind
	eng, err := harness.NewEngine(sess, fake, harness.WithEventSink(func(ev harness.Event) {
		seenKinds = append(seenKinds, ev.Kind)
	}))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	res, err := eng.RunTurn(context.Background(), "compute 42")
	if err != nil {
		t.Fatalf("RunTurn() error = %v", err)
	}
	if res.StopReason != harness.StopReasonEndTurn || res.Summary != "The answer is 42." {
		t.Fatalf("unexpected TurnResult: %+v", res)
	}
	if res.TurnsUsed != 2 {
		t.Fatalf("TurnsUsed = %d, want 2", res.TurnsUsed)
	}

	// Verify second request saw the bash output and meter status line.
	reqs := fake.Requests()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(reqs))
	}
	secondJSON, _ := json.Marshal(reqs[1].Items)
	if !strings.Contains(string(secondJSON), "42") || !strings.Contains(string(secondJSON), "[meter]") {
		t.Fatalf("second request missing bash output or meter line: %s", string(secondJSON))
	}
	if len(seenKinds) == 0 {
		t.Fatal("expected live events to be emitted")
	}
}

func TestEngineTranscriptSelfEditAndRollback(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	sess, err := store.Create(session.DefaultConfig(t.TempDir()))
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Turn 1: model edits transcript.json via bash to inject a malformed structure.
	// Turn 2: provider rejects with HTTP 400 -> engine automatically restores last_good and retries.
	// Turn 3: provider accepts restored transcript and finishes.
	editCmd := fmt.Sprintf(`printf '{"items":[{"role":"invalid_role","content":"oops"}]}' > %q`, sess.Transcript.Path())
	argsBytes, _ := json.Marshal(map[string]any{
		"command":     editCmd,
		"description": "Edit transcript file",
	})

	fake := provider.NewFakeProvider(
		provider.ScriptedTurn{
			Response: &provider.Response{
				ToolCalls: []provider.ToolCall{{
					ID:        "tc_edit",
					Name:      "bash",
					Arguments: argsBytes,
				}},
			},
		},
		provider.ScriptedTurn{
			Err: &provider.APIError{StatusCode: 400, Body: "invalid_role not allowed"},
		},
		provider.ScriptedTurn{
			Response: &provider.Response{Text: "Recovered after rollback."},
		},
	)

	var reverted bool
	eng, err := harness.NewEngine(sess, fake, harness.WithEventSink(func(ev harness.Event) {
		if ev.Kind == harness.EventTranscriptError {
			reverted = true
		}
	}))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	res, err := eng.RunTurn(context.Background(), "prune context")
	if err != nil {
		t.Fatalf("RunTurn() error = %v", err)
	}
	if !reverted {
		t.Fatal("expected transcript revert event after HTTP 400")
	}
	if res.StopReason != harness.StopReasonEndTurn || res.Summary != "Recovered after rollback." {
		t.Fatalf("unexpected TurnResult: %+v", res)
	}
}

func TestEngineCancellationKillsBash(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	sess, err := store.Create(session.DefaultConfig(t.TempDir()))
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	fake := provider.NewFakeProvider(provider.ScriptedTurn{
		Response: &provider.Response{
			ToolCalls: []provider.ToolCall{{
				ID:        "tc_sleep",
				Name:      "bash",
				Arguments: json.RawMessage(`{"command":"sleep 30","description":"Sleep"}`),
			}},
		},
	})

	eng, err := harness.NewEngine(sess, fake)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()

	res, err := eng.RunTurn(ctx, "hang")
	if err != nil {
		t.Fatalf("RunTurn() error = %v", err)
	}
	if res.StopReason != harness.StopReasonCancelled {
		t.Fatalf("StopReason = %q, want cancelled", res.StopReason)
	}
}
