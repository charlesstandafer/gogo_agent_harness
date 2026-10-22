package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestCreateElicitationRequestValidation(t *testing.T) {
	t.Run("valid session-scoped elicitation passes", func(t *testing.T) {
		req := schema.CreateElicitationRequest{
			SessionID: "sess-100",
			Message:   "Please enter your API key",
			Mode:      schema.ElicitationModeForm,
			RequestedSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"apiKey": map[string]any{"type": "string"},
				},
			},
		}
		if err := req.Validate(); err != nil {
			t.Fatalf("expected valid request, got error: %v", err)
		}

		data, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.CreateElicitationRequest
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.SessionID != "sess-100" || decoded.Mode != schema.ElicitationModeForm {
			t.Errorf("decoded mismatch: %+v", decoded)
		}
	})

	t.Run("valid request-scoped elicitation passes", func(t *testing.T) {
		req := schema.CreateElicitationRequest{
			RequestID:     "rpc-call-42",
			Message:       "Please authorize via web browser",
			Mode:          schema.ElicitationModeURL,
			URL:           "https://auth.example.com/login",
			ElicitationID: "el-99",
		}
		if err := req.Validate(); err != nil {
			t.Fatalf("expected valid request, got error: %v", err)
		}
	})

	t.Run("fails when both sessionId and requestId are set", func(t *testing.T) {
		req := schema.CreateElicitationRequest{
			SessionID: "sess-100",
			RequestID: "rpc-42",
			Message:   "Choose an option",
		}
		err := req.Validate()
		if err == nil {
			t.Fatal("expected error when both sessionId and requestId are provided, got nil")
		}
		expectedMsg := "sessionId and requestId are mutually exclusive"
		if err.Error() != expectedMsg {
			t.Errorf("expected error %q, got %q", expectedMsg, err.Error())
		}
	})

	t.Run("fails when neither sessionId nor requestId is set", func(t *testing.T) {
		req := schema.CreateElicitationRequest{
			Message: "Choose an option",
		}
		err := req.Validate()
		if err == nil {
			t.Fatal("expected error when neither scope is provided, got nil")
		}
	})

	t.Run("fails when message is missing", func(t *testing.T) {
		req := schema.CreateElicitationRequest{
			SessionID: "sess-100",
		}
		err := req.Validate()
		if err == nil {
			t.Fatal("expected error when message is missing, got nil")
		}
	})
}

func TestElicitationResponses(t *testing.T) {
	t.Run("accept response with content", func(t *testing.T) {
		resp := schema.NewAcceptElicitationResponse(map[string]any{"apiKey": "secret-123"})
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.CreateElicitationResponse
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.Action != schema.ElicitationActionAccept || decoded.Content["apiKey"] != "secret-123" {
			t.Errorf("decoded mismatch: %+v", decoded)
		}
	})

	t.Run("decline response", func(t *testing.T) {
		resp := schema.NewDeclineElicitationResponse()
		if resp.Action != schema.ElicitationActionDecline {
			t.Errorf("expected decline, got %s", resp.Action)
		}
	})

	t.Run("cancel response", func(t *testing.T) {
		resp := schema.NewCancelElicitationResponse()
		if resp.Action != schema.ElicitationActionCancel {
			t.Errorf("expected cancel, got %s", resp.Action)
		}
	})

	t.Run("complete notification round trip", func(t *testing.T) {
		notif := schema.CompleteElicitationNotification{
			ElicitationID: "el-123",
		}
		data, err := json.Marshal(notif)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		var decoded schema.CompleteElicitationNotification
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if decoded.ElicitationID != "el-123" {
			t.Errorf("expected el-123, got %s", decoded.ElicitationID)
		}
	})
}

func TestSetSessionConfigOptionRequest(t *testing.T) {
	t.Run("valid config option request passes", func(t *testing.T) {
		req := schema.SetSessionConfigOptionRequest{
			SessionID: "sess-1",
			ConfigID:  "model",
			Type:      "id",
			Value:     "claude-3-5-sonnet",
		}
		if err := req.Validate(); err != nil {
			t.Fatalf("validation error: %v", err)
		}
	})

	t.Run("missing required fields fail validation", func(t *testing.T) {
		req := schema.SetSessionConfigOptionRequest{
			ConfigID: "model",
		}
		if err := req.Validate(); err == nil {
			t.Error("expected error for missing sessionId")
		}

		req2 := schema.SetSessionConfigOptionRequest{
			SessionID: "sess-1",
		}
		if err := req2.Validate(); err == nil {
			t.Error("expected error for missing configId")
		}
	})
}
