package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestRequestPermissionRequest_V2RoundTrip(t *testing.T) {
	desc := "Need permission to execute bash command"
	toolID := "call_123"

	req := schema.RequestPermissionRequest{
		SessionID:   "sess_xyz",
		Title:       "Execute Shell Command",
		Description: &desc,
		Subject: &schema.AnyPermissionSubject{
			Subject: schema.CommandPermissionSubject{
				Type:       "command",
				Command:    "ls -la",
				Cwd:        "/workspace",
				ToolCallID: &toolID,
			},
		},
		Options: []schema.PermissionOption{
			{
				OptionID: "allow",
				Name:     "Allow",
				Kind:     schema.PermissionOptionKindAllowOnce,
			},
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var parsed schema.RequestPermissionRequest
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if parsed.Title != "Execute Shell Command" {
		t.Errorf("expected title 'Execute Shell Command', got %q", parsed.Title)
	}
	if parsed.Subject == nil {
		t.Fatalf("expected subject to be parsed")
	}
	cmdSub, ok := parsed.Subject.Subject.(schema.CommandPermissionSubject)
	if !ok {
		t.Fatalf("expected subject type CommandPermissionSubject, got %T", parsed.Subject.Subject)
	}
	if cmdSub.Command != "ls -la" || cmdSub.Cwd != "/workspace" {
		t.Errorf("unexpected command subject: %+v", cmdSub)
	}
}

func TestRequestPermissionRequest_ToolCallSubject(t *testing.T) {
	req := schema.RequestPermissionRequest{
		SessionID: "sess_xyz",
		Title:     "Read File",
		Subject: &schema.AnyPermissionSubject{
			Subject: schema.ToolCallPermissionSubject{
				Type: "tool_call",
				ToolCall: schema.ToolCallProgress{
					ToolCallID: "call_read_1",
					Name:       "read_file",
				},
			},
		},
		Options: []schema.PermissionOption{
			{
				OptionID: "allow-always",
				Name:     "Always Allow",
				Kind:     schema.PermissionOptionKindAllowAlways,
			},
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var parsed schema.RequestPermissionRequest
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if parsed.Subject == nil {
		t.Fatalf("expected non-nil subject")
	}
	toolSub, ok := parsed.Subject.Subject.(schema.ToolCallPermissionSubject)
	if !ok {
		t.Fatalf("expected ToolCallPermissionSubject, got %T", parsed.Subject.Subject)
	}
	if toolSub.ToolCall.ToolCallID != "call_read_1" || toolSub.ToolCall.Name != "read_file" {
		t.Errorf("unexpected tool call subject: %+v", toolSub)
	}
}
