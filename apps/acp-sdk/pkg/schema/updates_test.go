package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestSessionUpdateAutoDiscriminators(t *testing.T) {
	t.Run("AgentMessageChunk auto fills discriminator", func(t *testing.T) {
		chunk := schema.AgentMessageChunk{
			MessageID: "msg-1",
			Content: schema.AnyContentBlock{
				Block: schema.TextContentBlock{
					Type: "text",
					Text: "hello world",
				},
			},
		}

		data, err := json.Marshal(chunk)
		if err != nil {
			t.Fatalf("marshal failed: %v", err)
		}

		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("unmarshal map failed: %v", err)
		}

		if m["sessionUpdate"] != "agent_message_chunk" {
			t.Errorf("expected sessionUpdate agent_message_chunk, got %v", m["sessionUpdate"])
		}
		if m["messageId"] != "msg-1" {
			t.Errorf("expected messageId msg-1, got %v", m["messageId"])
		}
	})

	t.Run("StateUpdate auto fills discriminator", func(t *testing.T) {
		stopReason := schema.StopReasonEndTurn
		state := schema.StateUpdate{
			State:      schema.SessionStateIdle,
			StopReason: &stopReason,
		}

		data, err := json.Marshal(state)
		if err != nil {
			t.Fatalf("marshal failed: %v", err)
		}

		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("unmarshal map failed: %v", err)
		}

		if m["sessionUpdate"] != "state_update" {
			t.Errorf("expected sessionUpdate state_update, got %v", m["sessionUpdate"])
		}
		if m["state"] != "idle" {
			t.Errorf("expected state idle, got %v", m["state"])
		}
		if m["stopReason"] != "end_turn" {
			t.Errorf("expected stopReason end_turn, got %v", m["stopReason"])
		}
	})
}

func TestOpenUnionFallback(t *testing.T) {
	t.Run("preserves unknown vendor update without data loss", func(t *testing.T) {
		rawJSON := `{"sessionUpdate":"_vendor_status","customField":"special_value","count":42}`
		update, err := schema.UnmarshalSessionUpdate([]byte(rawJSON))
		if err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}

		other, ok := update.(schema.OtherSessionUpdate)
		if !ok {
			t.Fatalf("expected OtherSessionUpdate, got %T", update)
		}

		if other.SessionUpdateKind() != "_vendor_status" {
			t.Errorf("expected kind _vendor_status, got %q", other.SessionUpdateKind())
		}
		if other.Raw["customField"] != "special_value" {
			t.Errorf("expected customField special_value, got %v", other.Raw["customField"])
		}

		// Re-marshaling must preserve all fields
		marshaled, err := json.Marshal(other)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}

		var roundTrip map[string]any
		if err := json.Unmarshal(marshaled, &roundTrip); err != nil {
			t.Fatalf("unmarshal roundtrip error: %v", err)
		}

		if roundTrip["sessionUpdate"] != "_vendor_status" || roundTrip["customField"] != "special_value" {
			t.Errorf("roundtrip data lost: %s", string(marshaled))
		}
	})

	t.Run("rejects malformed known update instead of falling back", func(t *testing.T) {
		// agent_message_chunk requires content block object, not an integer
		malformedJSON := `{"sessionUpdate":"agent_message_chunk","content":12345}`
		_, err := schema.UnmarshalSessionUpdate([]byte(malformedJSON))
		if err == nil {
			t.Fatal("expected error for malformed known update, got nil")
		}
	})

	t.Run("rejects missing sessionUpdate discriminator", func(t *testing.T) {
		noDiscriminator := `{"foo":"bar"}`
		_, err := schema.UnmarshalSessionUpdate([]byte(noDiscriminator))
		if err == nil {
			t.Fatal("expected error for missing sessionUpdate discriminator, got nil")
		}
	})
}

func TestAllStandardDiscriminators(t *testing.T) {
	cases := []struct {
		name          string
		jsonInput     string
		expectedKind  string
		checkConcrete func(t *testing.T, u schema.SessionUpdate)
	}{
		{
			name:         "user_message_chunk",
			jsonInput:    `{"sessionUpdate":"user_message_chunk","messageId":"m1","content":{"type":"text","text":"hi"}}`,
			expectedKind: "user_message_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				chunk, ok := u.(schema.UserMessageChunk)
				if !ok || chunk.MessageID != "m1" {
					t.Fatalf("unexpected chunk: %+v", u)
				}
			},
		},
		{
			name:         "user_message",
			jsonInput:    `{"sessionUpdate":"user_message","messageId":"m2","content":[{"type":"text","text":"hello"}]}`,
			expectedKind: "user_message",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				msg, ok := u.(schema.UserMessageUpdate)
				if !ok || msg.MessageID != "m2" || len(msg.Content) != 1 {
					t.Fatalf("unexpected user message: %+v", u)
				}
			},
		},
		{
			name:         "agent_message_chunk",
			jsonInput:    `{"sessionUpdate":"agent_message_chunk","messageId":"m3","content":{"type":"text","text":"response"}}`,
			expectedKind: "agent_message_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				chunk, ok := u.(schema.AgentMessageChunk)
				if !ok || chunk.MessageID != "m3" {
					t.Fatalf("unexpected chunk: %+v", u)
				}
			},
		},
		{
			name:         "agent_message",
			jsonInput:    `{"sessionUpdate":"agent_message","messageId":"m4","content":[{"type":"text","text":"full response"}]}`,
			expectedKind: "agent_message",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				msg, ok := u.(schema.AgentMessageUpdate)
				if !ok || msg.MessageID != "m4" {
					t.Fatalf("unexpected agent message: %+v", u)
				}
			},
		},
		{
			name:         "agent_thought_chunk",
			jsonInput:    `{"sessionUpdate":"agent_thought_chunk","messageId":"m5","content":{"type":"text","text":"thinking..."}}`,
			expectedKind: "agent_thought_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				chunk, ok := u.(schema.AgentThoughtChunk)
				if !ok || chunk.MessageID != "m5" {
					t.Fatalf("unexpected chunk: %+v", u)
				}
			},
		},
		{
			name:         "agent_thought",
			jsonInput:    `{"sessionUpdate":"agent_thought","messageId":"m6","content":[{"type":"text","text":"thoughts"}]}`,
			expectedKind: "agent_thought",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				thought, ok := u.(schema.AgentThoughtUpdate)
				if !ok || thought.MessageID != "m6" {
					t.Fatalf("unexpected thought: %+v", u)
				}
			},
		},
		{
			name:         "state_update running",
			jsonInput:    `{"sessionUpdate":"state_update","state":"running"}`,
			expectedKind: "state_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				st, ok := u.(schema.StateUpdate)
				if !ok || st.State != schema.SessionStateRunning {
					t.Fatalf("unexpected state: %+v", u)
				}
			},
		},
		{
			name:         "state_update idle with stopReason",
			jsonInput:    `{"sessionUpdate":"state_update","state":"idle","stopReason":"end_turn","usage":{"totalTokens":100,"inputTokens":80,"outputTokens":20}}`,
			expectedKind: "state_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				st, ok := u.(schema.StateUpdate)
				if !ok || st.State != schema.SessionStateIdle || *st.StopReason != schema.StopReasonEndTurn {
					t.Fatalf("unexpected state: %+v", u)
				}
				if st.Usage == nil || st.Usage.TotalTokens != 100 {
					t.Fatalf("unexpected usage: %+v", st.Usage)
				}
			},
		},
		{
			name:         "state_update requires_action",
			jsonInput:    `{"sessionUpdate":"state_update","state":"requires_action"}`,
			expectedKind: "state_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				st, ok := u.(schema.StateUpdate)
				if !ok || st.State != schema.SessionStateRequiresAction {
					t.Fatalf("unexpected state: %+v", u)
				}
			},
		},
		{
			name:         "tool_call_content_chunk",
			jsonInput:    `{"sessionUpdate":"tool_call_content_chunk","toolCallId":"c1","content":{"type":"content","content":{"type":"text","text":"partial"}}}`,
			expectedKind: "tool_call_content_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				chunk, ok := u.(schema.ToolCallContentChunkUpdate)
				if !ok || chunk.ToolCallID != "c1" {
					t.Fatalf("unexpected tool call chunk: %+v", u)
				}
			},
		},
		{
			name:         "tool_call_update",
			jsonInput:    `{"sessionUpdate":"tool_call_update","toolCallId":"c2","name":"read_file","status":"completed"}`,
			expectedKind: "tool_call_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				prog, ok := u.(schema.ToolCallProgress)
				if !ok || prog.ToolCallID != "c2" || prog.Name != "read_file" {
					t.Fatalf("unexpected tool call progress: %+v", u)
				}
			},
		},
		{
			name:         "terminal_update",
			jsonInput:    `{"sessionUpdate":"terminal_update","terminalId":"term-1","command":"ls","exitStatus":{"exitCode":0}}`,
			expectedKind: "terminal_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				term, ok := u.(schema.TerminalUpdate)
				if !ok || term.TerminalID != "term-1" || term.ExitStatus.ExitCode != 0 {
					t.Fatalf("unexpected terminal update: %+v", u)
				}
			},
		},
		{
			name:         "terminal_output_chunk",
			jsonInput:    `{"sessionUpdate":"terminal_output_chunk","terminalId":"term-1","data":"aGVsbG8="}`,
			expectedKind: "terminal_output_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				term, ok := u.(schema.TerminalOutputChunk)
				if !ok || term.TerminalID != "term-1" || term.Data != "aGVsbG8=" {
					t.Fatalf("unexpected terminal output chunk: %+v", u)
				}
			},
		},
		{
			name:         "plan_update",
			jsonInput:    `{"sessionUpdate":"plan_update","plan":{"type":"items","entries":[]}}`,
			expectedKind: "plan_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				plan, ok := u.(schema.PlanUpdate)
				if !ok || plan.Plan == nil {
					t.Fatalf("unexpected plan update: %+v", u)
				}
			},
		},
		{
			name:         "plan_removed",
			jsonInput:    `{"sessionUpdate":"plan_removed","planId":"plan-9"}`,
			expectedKind: "plan_removed",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				rem, ok := u.(schema.PlanRemovedUpdate)
				if !ok || rem.PlanID != "plan-9" {
					t.Fatalf("unexpected plan removed: %+v", u)
				}
			},
		},
		{
			name:         "available_commands_update",
			jsonInput:    `{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"test"}]}`,
			expectedKind: "available_commands_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				cmd, ok := u.(schema.AvailableCommandsUpdate)
				if !ok || len(cmd.AvailableCommands) != 1 {
					t.Fatalf("unexpected available commands: %+v", u)
				}
			},
		},
		{
			name:         "config_option_update",
			jsonInput:    `{"sessionUpdate":"config_option_update","configOptions":[]}`,
			expectedKind: "config_option_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				cfg, ok := u.(schema.ConfigOptionUpdate)
				if !ok {
					t.Fatalf("unexpected config option update: %+v", u)
				}
				_ = cfg
			},
		},
		{
			name:         "session_info_update",
			jsonInput:    `{"sessionUpdate":"session_info_update","title":"New Title"}`,
			expectedKind: "session_info_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				info, ok := u.(schema.SessionInfoUpdate)
				if !ok || *info.Title != "New Title" {
					t.Fatalf("unexpected session info: %+v", u)
				}
			},
		},
		{
			name:         "usage_update",
			jsonInput:    `{"sessionUpdate":"usage_update","used":1000,"size":200000,"cost":{"amount":0.05,"currency":"USD"}}`,
			expectedKind: "usage_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				usage, ok := u.(schema.UsageUpdate)
				if !ok || usage.Used != 1000 || usage.Size != 200000 || usage.Cost.Amount != 0.05 {
					t.Fatalf("unexpected usage update: %+v", u)
				}
			},
		},
		{
			name:         "notice",
			jsonInput:    `{"sessionUpdate":"notice","severity":"info","title":"Maintenance","description":"System check scheduled"}`,
			expectedKind: "notice",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				notice, ok := u.(schema.SessionNotice)
				if !ok || notice.Severity != "info" || notice.Title != "Maintenance" {
					t.Fatalf("unexpected notice: %+v", u)
				}
			},
		},
		{
			name:         "compaction_update",
			jsonInput:    `{"sessionUpdate":"compaction_update","compactionId":"cmp-1","status":"in_progress"}`,
			expectedKind: "compaction_update",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				comp, ok := u.(schema.SessionCompactionUpdate)
				if !ok || comp.CompactionID != "cmp-1" || comp.Status != "in_progress" {
					t.Fatalf("unexpected compaction: %+v", u)
				}
			},
		},
		{
			name:         "compaction_summary_chunk",
			jsonInput:    `{"sessionUpdate":"compaction_summary_chunk","compactionId":"cmp-1","content":{"type":"text","text":"chunk"}}`,
			expectedKind: "compaction_summary_chunk",
			checkConcrete: func(t *testing.T, u schema.SessionUpdate) {
				compChunk, ok := u.(schema.SessionCompactionSummaryChunk)
				if !ok || compChunk.CompactionID != "cmp-1" {
					t.Fatalf("unexpected compaction chunk: %+v", u)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := schema.UnmarshalSessionUpdate([]byte(tc.jsonInput))
			if err != nil {
				t.Fatalf("failed to unmarshal %s: %v", tc.name, err)
			}
			if u.SessionUpdateKind() != tc.expectedKind {
				t.Errorf("expected kind %q, got %q", tc.expectedKind, u.SessionUpdateKind())
			}
			if tc.checkConcrete != nil {
				tc.checkConcrete(t, u)
			}
		})
	}
}

func TestSessionNotificationWrapper(t *testing.T) {
	rawJSON := `{"sessionId":"sess-abc","update":{"sessionUpdate":"state_update","state":"running"}}`
	var notif schema.SessionNotification
	if err := json.Unmarshal([]byte(rawJSON), &notif); err != nil {
		t.Fatalf("failed to unmarshal notification: %v", err)
	}

	if notif.SessionID != "sess-abc" {
		t.Errorf("expected session ID sess-abc, got %q", notif.SessionID)
	}
	stateUpdate, ok := notif.Update.Update.(schema.StateUpdate)
	if !ok || stateUpdate.State != schema.SessionStateRunning {
		t.Fatalf("unexpected inner update: %+v", notif.Update.Update)
	}

	marshaled, err := json.Marshal(notif)
	if err != nil {
		t.Fatalf("failed to re-marshal notification: %v", err)
	}

	var roundTrip schema.SessionNotification
	if err := json.Unmarshal(marshaled, &roundTrip); err != nil {
		t.Fatalf("failed to unmarshal roundtrip notification: %v", err)
	}
	if roundTrip.SessionID != "sess-abc" {
		t.Errorf("roundtrip session ID mismatch: %q", roundTrip.SessionID)
	}
}
