package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestPromptResponseUnmarshal(t *testing.T) {
	t.Run("valid v2 response populates messageId", func(t *testing.T) {
		raw := []byte(`{"messageId": "msg-12345", "_meta": {"source": "test"}}`)
		var resp schema.PromptResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}
		if resp.MessageID != "msg-12345" {
			t.Errorf("expected MessageID msg-12345, got %q", resp.MessageID)
		}
		if resp.FieldMeta["source"] != "test" {
			t.Errorf("expected _meta.source test, got %v", resp.FieldMeta["source"])
		}
		if err := resp.Validate(); err != nil {
			t.Errorf("expected valid response, got error: %v", err)
		}
	})

	t.Run("legacy v1 response with stopReason yields empty messageId and fails validation", func(t *testing.T) {
		raw := []byte(`{"stopReason": "end_turn"}`)
		var resp schema.PromptResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}
		if resp.MessageID != "" {
			t.Errorf("expected empty MessageID for legacy v1 response, got %q", resp.MessageID)
		}
		if err := resp.Validate(); err == nil {
			t.Error("expected validation error for missing messageId, got nil")
		}
	})
}

func TestPromptRequestValidation(t *testing.T) {
	t.Run("valid request passes validation", func(t *testing.T) {
		req := schema.PromptRequest{
			SessionID: "sess-abc",
			Prompt: []schema.AnyContentBlock{
				{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: "hello world",
					},
				},
			},
		}
		if err := req.Validate(); err != nil {
			t.Errorf("expected valid prompt request, got error: %v", err)
		}

		data, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.PromptRequest
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.SessionID != "sess-abc" {
			t.Errorf("expected session ID sess-abc, got %q", decoded.SessionID)
		}
	})

	t.Run("missing sessionId fails validation", func(t *testing.T) {
		req := schema.PromptRequest{
			Prompt: []schema.AnyContentBlock{
				{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: "hello",
					},
				},
			},
		}
		if err := req.Validate(); err == nil {
			t.Error("expected validation error for empty sessionId, got nil")
		}
	})

	t.Run("empty prompt blocks fail validation", func(t *testing.T) {
		req := schema.PromptRequest{
			SessionID: "sess-1",
			Prompt:    []schema.AnyContentBlock{},
		}
		if err := req.Validate(); err == nil {
			t.Error("expected validation error for empty prompt blocks, got nil")
		}
	})
}

func TestStopReasonConstants(t *testing.T) {
	expected := map[schema.StopReason]string{
		schema.StopReasonEndTurn:         "end_turn",
		schema.StopReasonMaxTokens:       "max_tokens",
		schema.StopReasonMaxTurnRequests: "max_turn_requests",
		schema.StopReasonRefusal:         "refusal",
		schema.StopReasonCancelled:       "cancelled",
	}

	for constant, val := range expected {
		if string(constant) != val {
			t.Errorf("StopReason %v = %q, want %q", constant, string(constant), val)
		}
	}
}

func TestCancelNotifications(t *testing.T) {
	t.Run("cancel session notification round trip", func(t *testing.T) {
		notif := schema.CancelSessionNotification{
			SessionID: "sess-999",
			FieldMeta: map[string]any{"reason": "user requested"},
		}
		data, err := json.Marshal(notif)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.CancelSessionNotification
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.SessionID != "sess-999" {
			t.Errorf("expected sessionId sess-999, got %q", decoded.SessionID)
		}
	})

	t.Run("cancel request notification round trip", func(t *testing.T) {
		notif := schema.CancelRequestNotification{
			RequestID: "req-42",
		}
		data, err := json.Marshal(notif)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.CancelRequestNotification
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.RequestID != "req-42" {
			t.Errorf("expected requestId req-42, got %v", decoded.RequestID)
		}
	})
}
