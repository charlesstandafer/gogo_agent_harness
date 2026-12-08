# FreeHand Parity Checklist (`apps/noharness`)

Reference: `~/PycharmProjects/FreeHand/src/freehand/`

| Capability | FreeHand Reference | `apps/noharness` Implementation | Status |
|---|---|---|---|
| ~200-word descriptive system prompt (no rules/workflows) | `prompt.md` | `pkg/harness/prompt.md` + `RenderPrompt` | Done |
| Single `bash` tool (`command`, `timeout_s`, `description`) | `runtime/agent.py:tool_specs` | `pkg/shell/bash.go:ToolSpec` | Done |
| Process-group kill on timeout & cancel (`Setpgid`) | `runtime/agent.py:tool_bash` | `pkg/shell/bash.go:Executor.Run` | Done |
| Live tool output streaming + disk spill (`log/outputs/`) | `runtime/agent.py`, `control.py` | `pkg/shell/bash.go` + `pkg/session` | Done |
| Middle truncation for long tool outputs | `runtime/agent.py:truncate_middle` | `pkg/session/transcript.go:TruncateMiddle` | Done |
| Self-editable `transcript.json` + SHA-256 edit detection | `runtime/agent.py:load_transcript_if_edited` | `pkg/session/transcript.go:LoadIfEdited` | Done |
| Mid-turn edit adoption before framework overwrite | `runtime/agent.py:run_turn` | `pkg/harness/engine.go` (after tool call + loop top) | Done |
| Auto-rollback to `.state/transcript.last_good.json` on 400/422 | `runtime/agent.py:run_turn` | `pkg/harness/engine.go` + `RestoreLastGood` | Done |
| Immutable `log/journal.jsonl` + session replay | `control.py:history`, `acp.py:replay` | `pkg/session/session.go` + `pkg/bridge/agent.go:replayJournal` | Done |
| Per-turn economic meter (turn, context, cache %, $, elapsed) | `runtime/agent.py:status_line` | `pkg/meter/meter.go` | Done |
| ACP bridge without altering model loop/tools | `acp.py` (v1) | `pkg/bridge/agent.go` (ACP v2 via `apps/acp-sdk`) | Done |
| ACP session fork / list / resume / delete / config options | Partial in v1 `acp.py` | Full ACP v2 in `pkg/bridge/agent.go` | Done |
| Private Unix-socket MCP proxy (zero LLM tool-schema bloat) | `acp_mcp.py` | `pkg/bridge/mcp_proxy.go` + `noharness mcp` | Done |
| First-message `<context>` block (`AGENTS.md`/`CLAUDE.md`, `SKILL.md` lazy index, trust gate) | `session.py:context_block`, `skills` | `pkg/session/{skills,context}.go` + `pkg/harness/engine.go` + `noharness skills` | Done |
| Slash command expansion (`/skill-name`, `/init`, `/review`, `commands/*.md`) | `usercommands.py` | `pkg/session/commands.go` + `pkg/harness/engine.go` | Done |
| Editor document sync without system-prompt bloat | N/A (ACP v2) | `pkg/bridge/agent.go` → `.state/editor_state.json` | Done |
| Optional per-turn filesystem undo snapshots | `snapshots.py` | Deferred (next iteration / TUI phase) | Planned |
| Multi-provider native adapters (Anthropic, Vertex, Bedrock) | `runtime/providers.py` | OpenAI-compatible SSE + FakeProvider done; Anthropic/Gemini direct planned | Planned |
