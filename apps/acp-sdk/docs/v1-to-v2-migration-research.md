# ACP v1 vs. ACP v2 Comparative Research & Codebase Audit

## 1. Executive Summary

A comprehensive audit was performed across:
1. **The half-started Go SDK** (`apps/acp-sdk/pkg`)
2. **The official Python ACP SDK** (`python-sdk/`)
3. **The upstream ACP Protocol Schemas** (`python-sdk/schema/` v1 vs `python-sdk/schema/v2/`)

### Key Finding
The initial Go implementation in `apps/acp-sdk/pkg` was constructed primarily against **ACP v1 specifications** with an incomplete attempt to graft v2 session updates on top. Consequently, it suffered from:
1. **Immediate compilation failures** (broken symbol names: `transport.DefaultMaxBufferSize`, `connection.ErrMethodNotFound`, `connection.NewRequestError`).
2. **Architectural protocol mismatch**: It implemented obsolete ACP v1 methods (`fs/read_text_file`, `terminal/create`, `authenticate`, `session/load`, synchronous prompt response with `stopReason`) while ACP v2 has completely deprecated or superseded these patterns.

---

## 2. In-Depth Delta: ACP v1 vs ACP v2

| Feature Area | ACP v1 (`schema.json`) | ACP v2 (`schema/v2/schema.json`) | Architectural Impact / Migration Action |
|---|---|---|---|
| **Protocol Version** | `1` | `2` | Must bump version check; strict rejection of mismatched versions with `-32602` (Invalid Params). |
| **Handshake Request** | `clientInfo`, `clientCapabilities` | `info`, `capabilities` | Struct fields unified. v1 field names fail JSON schema validation in v2. |
| **Handshake Response** | `agentInfo`, `agentCapabilities` | `info`, `capabilities` | Same unification on agent side. |
| **Auth Methods** | `authenticate`, `logout` | `auth/login`, `auth/logout` | Method names updated; payloads require `method_id` string. |
| **Prompt Execution** | Synchronous completion in `PromptResponse` with `stopReason`. | Decoupled asynchronous: `PromptResponse` returns `messageId`; execution streams via `session/update` until `state_update: idle`. | Critical architectural shift. In v2, `PromptResponse` does NOT block until turn ends; it returns immediately once inserted into session. |
| **Direct FS RPCs** | `fs/read_text_file`, `fs/write_text_file` | **Removed** from Client RPC surface. | In v2, file operations are performed via MCP servers (`mcp_servers` in `session/new`) or tool call notifications. |
| **Direct Terminal RPCs** | `terminal/create`, `terminal/output`, `terminal/release`, etc. | **Removed** from Client RPC surface. | In v2, terminal activity is streamed as session updates (`terminal_update`, `terminal_output_chunk`) or delegated to an MCP terminal server. |
| **Session Modes** | `session/set_mode` | **Removed** | Session modes are unified under `session/set_config_option`. |
| **Session Loading** | `session/load` | **Removed** | Replaced by `session/resume` with optional `replay_from`. |
| **Config Options** | Complex nested objects | Flattened typed union: `boolean`, `id`, or custom vendor string. | Simplifies client UI rendering for toggles and dropdowns. |
| **Elicitation** | Basic input request | Discriminated multi-mode: `form`, `url`, or custom with JSON-schema validation. | Richer modal forms and web-based OAuth redirects. |
| **Cancellation** | Ambiguous scope | Two distinct primitives: `$/cancel_request` (RPC frame level) vs `session/cancel` (session level). | Must handle both: aborting pending network calls vs stopping an agent's background inference loop. |

---

## 3. Audit of Existing Go Codebase (`apps/acp-sdk/pkg`)

### 3.1 What Was Discovered

1. **`pkg/transport/`**:
   * `NDJSONTransport` (`ndjson.go`): Solid buffer-handling implementation using `bufio.Reader.ReadLine()`, but had minor naming divergence (`WithMaxBufferLimit` vs `WithMaxBufferSize`).
   * `MemoryTransport` (`memory.go`): Excellent in-memory transport using Go channels. Tests pass cleanly.
   * `ProcessTransport` (`process.go`): Clean wrapper for spawning agent child processes with connected stdio.
   * **Verdict**: Retain and build upon.

2. **`pkg/connection/`**:
   * `Connection` (`connection.go`): Excellent JSON-RPC 2.0 bidirectional implementation with goroutine supervisor (`TaskSupervisor`), thread-safe maps, and automatic `$/cancel_request` generation on context cancellation.
   * `RequestError` (`errors.go`): Had standard codes but lacked `ErrMethodNotFound` sentinel.
   * **Verdict**: Retain and harden.

3. **`pkg/task/`**:
   * `TaskSupervisor` (`supervisor.go`) and `MessageSender` (`sender.go`): High-quality concurrency management matching Go best practices (`go-concurrency`).
   * **Verdict**: Retain.

4. **`pkg/schema/`**:
   * Mixed v1 and v2 structs. Included deprecated types (`fs.go`, `terminal.go`, `load_session`, etc.).
   * In `initialize.go`, still used v1 names (`ClientInfo`, `ClientCapabilities`, `AgentInfo`).
   * In `prompt.go`, `PromptResponse` had `StopReason` instead of `MessageID`.
   * **Verdict**: Dispose of v1 legacy structs; introduce pure v2 schema generated or mapped directly from `python-sdk/schema/v2/schema.json`.

5. **`pkg/acp/`**:
   * `Agent` and `Client` interfaces in `agent.go` and `client.go` had 25+ v1 methods (`ReadTextFile`, `WriteTextFile`, `CreateTerminal`, etc.).
   * Lacked the strict v2 initialization state machine (`uninitialized` -> `initializing` -> `initialized`).
   * `client.Prompt()` had an experimental `sessionUpdateTracker` that attempted to wait for session updates during the prompt call, which violates the asynchronous nature of v2.
   * **Verdict**: Refactor into a clean v2 API matching `python-sdk/src/acp/experimental/v2`.

---

## 4. Python SDK v2 Reference Architecture Analysis

In `python-sdk/src/acp/experimental/v2/`:
1. **Strict Initialization Gate** (`_initialization.py`):
   * State is tracked via `InitializationState` (`uninitialized`, `initializing`, `initialized`, `failed`).
   * Every method call delegates to `await state.require(method)`.
   * Concurrent calls during initialization wait on an `asyncio.Event`.
2. **Method Routing** (`_router.py`):
   * Protocol specs are built from Python type annotations.
   * If a method is not implemented on the target class, it returns `-32601` (`MethodNotFound`).
   * If a notification is received without a handler, it is quietly ignored (never errors).
3. **Decoupled Prompt Semantics**:
   * As demonstrated in `tests/test_v2_runtime.py`, `PromptResponse` returns immediately with `messageId`.
   * Session updates (`RunningSessionStateUpdate`, `UserMessageUpdate`, `AgentMessageChunk`, `IdleSessionStateUpdate`) are sent independently over the connection.

---

## 5. Acceptance Criteria Checklist for Go v2 Parity

To ensure no slop, shortcuts, or fake stamping:
* [x] Fix compilation errors and make all existing unit tests pass cleanly.
* [ ] Replace v1 `Agent` and `Client` interfaces with strict v2 contracts.
* [ ] Implement `InitializationState` machine rejecting uninitialized traffic with `-32600`.
* [ ] Enforce protocol version agreement (`protocolVersion == 2`, rejection with `-32602`).
* [ ] Full support for polymorphic `SessionUpdate` decoding via `sessionUpdate` discriminator.
* [ ] Wire up real end-to-end examples (`EchoAgent`, `InteractiveClient`, `Duet`) operating over `NDJSONTransport` and `ProcessTransport` with zero hardcoded mocks.
