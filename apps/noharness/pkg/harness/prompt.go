// Package harness implements the minimal FreeHand-style "no-harness" ReAct
// engine: one ~200-word descriptive prompt, one bash tool, self-editable
// transcript.json with rollback, and a per-turn economic meter.
package harness

import (
	_ "embed"
	"strings"
)

//go:embed prompt.md
var defaultPromptTemplate string

// RenderPrompt fills {transcript_path} in the embedded minimal system prompt.
func RenderPrompt(transcriptPath string) string {
	return strings.ReplaceAll(defaultPromptTemplate, "{transcript_path}", transcriptPath)
}
