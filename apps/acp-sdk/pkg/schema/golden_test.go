package schema_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestGoldenFixtures(t *testing.T) {
	goldenDir := filepath.Join("..", "..", "testdata", "golden")

	cases := []struct {
		file     string
		targetFn func() any
	}{
		{"cancel_notification.json", func() any { return &schema.CancelNotification{} }},
		{"content_audio.json", func() any { return &schema.AudioContentBlock{} }},
		{"content_image.json", func() any { return &schema.ImageContentBlock{} }},
		{"content_resource_blob.json", func() any { return &schema.EmbeddedResourceContentBlock{} }},
		{"content_resource_link.json", func() any { return &schema.ResourceLinkContentBlock{} }},
		{"content_resource_text.json", func() any { return &schema.EmbeddedResourceContentBlock{} }},
		{"content_text.json", func() any { return &schema.TextContentBlock{} }},
		{"fs_read_text_file_request.json", func() any { return &schema.ReadTextFileRequest{} }},
		{"fs_read_text_file_response.json", func() any { return &schema.ReadTextFileResponse{} }},
		{"fs_write_text_file_request.json", func() any { return &schema.WriteTextFileRequest{} }},
		{"initialize_request.json", func() any { return &schema.InitializeRequest{} }},
		{"initialize_response.json", func() any { return &schema.InitializeResponse{} }},
		{"new_session_request.json", func() any { return &schema.NewSessionRequest{} }},
		{"new_session_response.json", func() any { return &schema.NewSessionResponse{} }},
		{"permission_outcome_cancelled.json", func() any { return &schema.DeniedOutcome{} }},
		{"permission_outcome_selected.json", func() any { return &schema.AllowedOutcome{} }},
		{"prompt_request.json", func() any { return &schema.PromptRequest{} }},
		{"prompt_response.json", func() any { return &schema.PromptResponse{} }},
		{"request_permission_request.json", func() any { return &schema.RequestPermissionRequest{} }},
		{"request_permission_response_selected.json", func() any { return &schema.RequestPermissionResponse{} }},
		{"session_update_agent_message_chunk.json", func() any { return &schema.AgentMessageChunk{} }},
		{"session_update_agent_thought_chunk.json", func() any { return &schema.AgentThoughtChunk{} }},
		{"session_update_compaction_summary_chunk.json", func() any { return &schema.SessionUpdateCompactionSummaryChunk{} }},
		{"session_update_compaction_update.json", func() any { return &schema.SessionUpdateCompactionUpdate{} }},
		{"session_update_config_option_update.json", func() any { return &schema.ConfigOptionUpdate{} }},
		{"session_update_plan.json", func() any { return &schema.AgentPlanUpdate{} }},
		{"session_update_tool_call.json", func() any { return &schema.ToolCallStart{} }},
		{"session_update_tool_call_edit.json", func() any { return &schema.ToolCallStart{} }},
		{"session_update_tool_call_locations_rawinput.json", func() any { return &schema.ToolCallStart{} }},
		{"session_update_tool_call_read.json", func() any { return &schema.ToolCallStart{} }},
		{"session_update_tool_call_update_content.json", func() any { return &schema.ToolCallProgress{} }},
		{"session_update_tool_call_update_more_fields.json", func() any { return &schema.ToolCallProgress{} }},
		{"session_update_user_message_chunk.json", func() any { return &schema.UserMessageChunk{} }},
		{"set_session_config_option_request.json", func() any { return &schema.SetSessionConfigOptionRequest{} }},
		{"set_session_config_option_response.json", func() any { return &schema.SetSessionConfigOptionResponse{} }},
		{"tool_content_content_text.json", func() any { return &schema.ContentToolCallContent{} }},
		{"tool_content_diff.json", func() any { return &schema.FileEditToolCallContent{} }},
		{"tool_content_diff_no_old.json", func() any { return &schema.FileEditToolCallContent{} }},
		{"tool_content_terminal.json", func() any { return &schema.TerminalToolCallContent{} }},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join(goldenDir, tc.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read %s: %v", path, err)
			}

			target := tc.targetFn()
			if err := json.Unmarshal(data, target); err != nil {
				t.Fatalf("failed to unmarshal %s into %T: %v", tc.file, target, err)
			}

			marshaled, err := json.Marshal(target)
			if err != nil {
				t.Fatalf("failed to marshal %T: %v", target, err)
			}
			if len(marshaled) == 0 {
				t.Fatalf("marshaled output is empty for %s", tc.file)
			}
		})
	}
}

func TestPolymorphicUnmarshal(t *testing.T) {
	goldenDir := filepath.Join("..", "..", "testdata", "golden")

	sessionUpdateFiles := []string{
		"session_update_agent_message_chunk.json",
		"session_update_agent_thought_chunk.json",
		"session_update_compaction_summary_chunk.json",
		"session_update_compaction_update.json",
		"session_update_config_option_update.json",
		"session_update_plan.json",
		"session_update_tool_call.json",
		"session_update_tool_call_edit.json",
		"session_update_tool_call_locations_rawinput.json",
		"session_update_tool_call_read.json",
		"session_update_tool_call_update_content.json",
		"session_update_tool_call_update_more_fields.json",
		"session_update_user_message_chunk.json",
	}

	for _, f := range sessionUpdateFiles {
		t.Run("PolymorphicUpdate_"+f, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(goldenDir, f))
			if err != nil {
				t.Fatalf("read file %s: %v", f, err)
			}

			var anyUpdate schema.AnySessionUpdate
			if err := json.Unmarshal(data, &anyUpdate); err != nil {
				t.Fatalf("unmarshal polymorphic session update %s: %v", f, err)
			}
			if anyUpdate.Update == nil {
				t.Fatalf("expected non-nil update for %s", f)
			}
		})
	}

	contentFiles := []string{
		"content_text.json",
		"content_image.json",
		"content_audio.json",
		"content_resource_blob.json",
		"content_resource_link.json",
		"content_resource_text.json",
	}

	for _, f := range contentFiles {
		t.Run("PolymorphicContent_"+f, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(goldenDir, f))
			if err != nil {
				t.Fatalf("read file %s: %v", f, err)
			}

			var anyContent schema.AnyContentBlock
			if err := json.Unmarshal(data, &anyContent); err != nil {
				t.Fatalf("unmarshal polymorphic content block %s: %v", f, err)
			}
			if anyContent.Block == nil {
				t.Fatalf("expected non-nil content block for %s", f)
			}
		})
	}
}
