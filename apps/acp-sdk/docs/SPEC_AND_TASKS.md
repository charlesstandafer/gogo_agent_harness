# Go ACP v2: Engineering Specification & Task Breakdown

This document provides the task-by-task execution roadmap for building the Go ACP v2 SDK with complete feature parity to the upstream protocol schema (`schema-v2.0.0-alpha.5`) and the Python reference implementation (`python-sdk/src/acp/experimental/v2`).

Every task is mapped directly to:
1. **Python Equivalent Source & Test References**
2. **Applicable Go Skills & Repository Idioms**
3. **Exact Target Files in `apps/acp-sdk`**
4. **Technical Invariants & Acceptance Criteria**

---

## Architecture Traceability Matrix

```
ACP v2 Layer             Go Target Package           Python Equivalent Ref             Key Go Skills
---------------------------------------------------------------------------------------------------------
1. Data Model & Wire     pkg/schema/                 python-sdk/schema/v2/             go-data-structures
                                                     python-sdk/src/acp/               go-declarations
                                                     experimental/v2/schema.py         go-testing

2. Transport & Framing   pkg/transport/              python-sdk/src/acp/_transport.py  go-defensive
                                                     python-sdk/src/acp/stdio.py       go-concurrency

3. JSON-RPC Engine       pkg/connection/             python-sdk/src/acp/connection.py  go-concurrency
                                                     python-sdk/src/acp/task/          go-error-handling
                                                                                       go-context

4. Handshake & Gating    pkg/acp/initialization.go   python-sdk/src/acp/               go-concurrency
                                                     experimental/v2/                  go-error-handling
                                                     _initialization.py                go-defensive

5. Routing & Dispatch    pkg/acp/router.go           python-sdk/src/acp/               go-interfaces
                                                     experimental/v2/_router.py        go-functions
                                                     _methods.py

6. Agent/Client Facade   pkg/acp/agent.go            python-sdk/src/acp/               go-interfaces
                         pkg/acp/client.go           experimental/v2/agent.py          go-functional-options
                                                     client.py                         go-context

7. End-to-End Apps       examples/echo-agent/        python-sdk/examples/echo_agent.py go-packages
                         examples/client/            python-sdk/examples/client.py     go-style-core
                         examples/duet/              python-sdk/examples/duet.py       go-testing
```

---

## Epic 1: Pure ACP v2 Schema Overhaul (`pkg/schema`)

The schema layer must be pruned of obsolete v1 structures (`fs/*`, `terminal/*` RPC requests, `session/load`, `session/set_mode`) and aligned with `python-sdk/schema/v2/schema.json`.

### Task 1.1: Core Handshake & Metadata Schema Alignment [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/schema/meta.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/meta.go)
  * [apps/acp-sdk/pkg/schema/initialize.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/initialize.go)
  * [apps/acp-sdk/pkg/acp/version.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/version.go)
  * [apps/acp-sdk/pkg/schema/initialize_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/initialize_test.go)
* **Python Equivalent**:
  * `python-sdk/schema/v2/meta.json`
  * `python-sdk/src/acp/experimental/v2/meta.py` (`AGENT_METHODS`, `CLIENT_METHODS`, `PROTOCOL_VERSION = 2`)
  * `python-sdk/schema/v2/schema.json#/$defs/InitializeRequest`
  * `python-sdk/schema/v2/schema.json#/$defs/InitializeResponse`
* **Go Skills Applied**:
  * `go-declarations`: Use explicit struct tags, avoid `interface{}` in favor of `any`.
  * `go-naming`: Clear, idiomatic names without stutter.
* **Specification Details**:
  1. `acp.ProtocolVersion` must be `const ProtocolVersion = 2`.
  2. `schema.InitializeRequest` must use:
     ```go
     type InitializeRequest struct {
         ProtocolVersion int                 `json:"protocolVersion"`
         Info            Implementation      `json:"info"`
         Capabilities    *ClientCapabilities `json:"capabilities,omitempty"`
         FieldMeta       map[string]any      `json:"_meta,omitempty"`
     }
     ```
     *(Remove legacy v1 `ClientInfo` and `ClientCapabilities` properties)*.
  3. `schema.InitializeResponse` must use:
     ```go
     type InitializeResponse struct {
         ProtocolVersion int                `json:"protocolVersion"`
         Info            Implementation     `json:"info"`
         Capabilities    *AgentCapabilities `json:"capabilities,omitempty"`
         AuthMethods     []AuthMethod       `json:"authMethods,omitempty"`
         FieldMeta       map[string]any     `json:"_meta,omitempty"`
     }
     ```
     *(Remove legacy v1 `AgentInfo` and `AgentCapabilities` properties)*.
  4. Update `meta.go` constants to match `python-sdk/schema/v2/meta.json`:
     * Agent methods: `MethodInitialize` ("initialize"), `MethodAuthLogin` ("auth/login"), `MethodAuthLogout` ("auth/logout"), `MethodProvidersList` ("providers/list"), `MethodProvidersSet` ("providers/set"), `MethodProvidersDisable` ("providers/disable"), `MethodSessionNew` ("session/new"), `MethodSessionList` ("session/list"), `MethodSessionDelete` ("session/delete"), `MethodSessionFork` ("session/fork"), `MethodSessionResume` ("session/resume"), `MethodSessionClose` ("session/close"), `MethodSessionSetConfigOption` ("session/set_config_option"), `MethodSessionPrompt` ("session/prompt"), `MethodSessionCancel` ("session/cancel"), `MethodMcpMessage` ("mcp/message"), `MethodNesStart` ("nes/start"), `MethodNesSuggest` ("nes/suggest"), `MethodNesAccept` ("nes/accept"), `MethodNesReject` ("nes/reject"), `MethodNesClose` ("nes/close"), `MethodDocumentDidOpen` ("document/didOpen"), `MethodDocumentDidChange` ("document/didChange"), `MethodDocumentDidClose` ("document/didClose"), `MethodDocumentDidSave` ("document/didSave"), `MethodDocumentDidFocus` ("document/didFocus").
     * Client methods: `MethodSessionRequestPermission` ("session/request_permission"), `MethodSessionUpdate` ("session/update"), `MethodMcpConnect` ("mcp/connect"), `MethodMcpMessage` ("mcp/message"), `MethodMcpDisconnect` ("mcp/disconnect"), `MethodElicitationCreate` ("elicitation/create"), `MethodElicitationComplete` ("elicitation/complete").
     * Protocol methods: `MethodCancelRequest` ("$/cancel_request").
* **Acceptance Criteria**:
  * Marshaled `InitializeRequest` contains `"info"` and `"capabilities"`.
  * Unit tests assert strict JSON round-trip matching `python-sdk/schema/v2/schema.json`.

---

### Task 1.2: Decoupled Prompt Schema (`PromptRequest` & `PromptResponse`) [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/schema/prompt.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/prompt.go)
  * [apps/acp-sdk/pkg/schema/prompt_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/prompt_test.go)
  * [apps/acp-sdk/testdata/golden/prompt_response.json](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/testdata/golden/prompt_response.json)
* **Python Equivalent**:
  * `python-sdk/schema/v2/schema.json#/$defs/PromptRequest`
  * `python-sdk/schema/v2/schema.json#/$defs/PromptResponse`
  * `python-sdk/tests/test_v2_routing.py::test_v2_route_validation_and_empty_responses_remain_strict`
* **Go Skills Applied**:
  * `go-declarations`: Use non-pointer string for required fields.
  * `go-defensive`: Ensure required wire fields cannot be omitted.
* **Specification Details**:
  1. `PromptResponse` in ACP v2 represents the agent acknowledging the prompt insertion into the conversation:
     ```go
     type PromptResponse struct {
         MessageID string         `json:"messageId"`
         FieldMeta map[string]any `json:"_meta,omitempty"`
     }
     ```
  2. `PromptResponse` **MUST NOT** include `StopReason`. (Stop reasons are reported exclusively via `StateUpdate` session updates).
* **Acceptance Criteria**:
  * JSON unmarshaling of `{"messageId": "msg-123"}` populates `resp.MessageID`.
  * An attempt to unmarshal legacy v1 `{"stopReason": "end_turn"}` yields an empty or invalid `MessageID`.

---

### Task 1.3: Polymorphic Session Update Engine [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/schema/updates.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/updates.go)
  * [apps/acp-sdk/pkg/schema/updates_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/updates_test.go)
* **Python Equivalent**:
  * `python-sdk/schema/v2/schema.json#/$defs/SessionUpdate`
  * `python-sdk/schema/v2/schema.json#/$defs/StateUpdate`
  * `python-sdk/src/acp/experimental/v2/schema.py`
  * `python-sdk/tests/test_v2_schema.py::test_v2_models_fill_protocol_discriminators`
  * `python-sdk/tests/test_v2_schema.py::test_v2_open_union_preserves_unknown_updates`
* **Go Skills Applied**:
  * `go-interfaces`: `SessionUpdate` interface with `SessionUpdateKind() string`.
  * `go-data-structures`: Fast discriminator map dispatch, unmarshaling without copying.
  * `go-error-handling`: Fail with informative error on malformed known updates, preserve unknown updates in open-union fallback.
* **Specification Details**:
  1. Implement all 20 ACP v2 update types keyed by `"sessionUpdate"`:
     * `user_message_chunk` (`UserMessageChunk`)
     * `user_message` (`UserMessageUpdate`)
     * `agent_message_chunk` (`AgentMessageChunk`)
     * `agent_message` (`AgentMessageUpdate`)
     * `agent_thought_chunk` (`AgentThoughtChunk`)
     * `agent_thought` (`AgentThoughtUpdate`)
     * `state_update` (`StateUpdate`: `RunningStateUpdate`, `IdleStateUpdate`, `RequiresActionStateUpdate`)
     * `tool_call_update` (`SessionToolCallUpdate`)
     * `tool_call_content_chunk` (`ToolCallContentChunkUpdate`)
     * `terminal_update` (`SessionTerminalUpdate`)
     * `terminal_output_chunk` (`SessionTerminalOutputChunk`)
     * `plan_update` (`SessionPlanUpdate`)
     * `plan_removed` (`SessionPlanRemovedUpdate`)
     * `available_commands_update` (`AvailableCommandsUpdate`)
     * `config_option_update` (`ConfigOptionUpdate`)
     * `session_info_update` (`SessionInfoUpdate`)
     * `usage_update` (`UsageUpdate`)
     * `notice` (`SessionNotice`)
     * `compaction_update` (`SessionCompactionUpdate`)
     * `compaction_summary_chunk` (`SessionCompactionSummaryChunk`)
     * Open union fallback: `OtherSessionUpdate` (captures unknown future updates preserving raw fields).
  2. `StateUpdate` implementation:
     ```go
     type StateUpdate struct {
         SessionUpdate string         `json:"sessionUpdate"` // "state_update"
         State         string         `json:"state"`         // "running" | "idle" | "requires_action"
         StopReason    *StopReason    `json:"stopReason,omitempty"`
         FieldMeta     map[string]any `json:"_meta,omitempty"`
     }
     ```
* **Acceptance Criteria**:
  * Unmarshaling any golden fixture from `testdata/golden/` succeeds.
  * Marshaling any update struct produces the required `"sessionUpdate"` tag.
  * Unknown session update tags unmarshal into `OtherSessionUpdate` without data loss.

---

### Task 1.4: Purge Obsolete v1 Schemas & Update Session Config / Elicitation [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/schema/session.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/session.go)
  * [apps/acp-sdk/pkg/schema/elicitation.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/elicitation.go)
  * [apps/acp-sdk/pkg/schema/elicitation_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/elicitation_test.go)
  * Deleted `apps/acp-sdk/pkg/schema/fs.go` (obsolete).
  * Deleted `apps/acp-sdk/pkg/schema/terminal.go` (obsolete).
* **Python Equivalent**:
  * `python-sdk/schema/v2/schema.json#/$defs/SetSessionConfigOptionRequest`
  * `python-sdk/schema/v2/schema.json#/$defs/CreateElicitationRequest`
  * `python-sdk/src/acp/experimental/v2/_params.py`
* **Go Skills Applied**:
  * `go-packages`: Delete obsolete files to avoid dead code accumulation.
  * `go-defensive`: Validate mutually exclusive fields (`sessionId` vs `requestId` in elicitation).
* **Specification Details**:
  1. Delete `fs.go`.
  2. Implement flattened `SetSessionConfigOptionRequest`:
     ```go
     type SetSessionConfigOptionRequest struct {
         ConfigID  string         `json:"configId"`
         SessionID string         `json:"sessionId"`
         Type      string         `json:"type"` // "boolean", "id", or custom vendor string
         Value     any            `json:"value"`
         FieldMeta map[string]any `json:"_meta,omitempty"`
     }
     ```
  3. Implement v2 Elicitation supporting `form`, `url`, and custom modes with mutually exclusive `SessionID` vs `RequestID`.
* **Acceptance Criteria**:
  * `pkg/schema` contains no references to `fs/read_text_file` or `terminal/create`.
  * Elicitation validation fails if both `SessionID` and `RequestID` are set.

---

## Epic 2: Handshake & Initialization State Machine (`pkg/acp/initialization.go`)

ACP v2 mandates that no application method may execute before an explicit initialization handshake.

### Task 2.1: Initialization State Controller [COMPLETED]
* **Target Files**:
  * `apps/acp-sdk/pkg/acp/initialization.go` (new)
  * `apps/acp-sdk/pkg/acp/initialization_test.go` (new)
* **Python Equivalent**:
  * `python-sdk/src/acp/experimental/v2/_initialization.py` (`InitializationState`)
  * `python-sdk/tests/test_v2_runtime.py::test_v2_runtime_rejects_calls_before_initialize`
  * `python-sdk/tests/test_v2_runtime.py::test_v2_runtime_rejects_a_different_protocol_version`
  * `python-sdk/tests/test_v2_runtime.py::test_v2_runtime_rejects_a_mismatched_initialize_response`
* **Go Skills Applied**:
  * `go-concurrency`: Use `sync.Mutex` and `chan struct{}` (ready signal) for race-free coordination.
  * `go-error-handling`: Return standard JSON-RPC codes `-32600` and `-32602`.
* **Specification Details**:
  1. State model:
     ```go
     type InitPhase int
     const (
         PhaseUninitialized InitPhase = iota
         PhaseInitializing
         PhaseInitialized
         PhaseFailed
     )
     ```
  2. Controller methods:
     * `Begin(req schema.InitializeRequest) error`:
       * If phase $\ne$ `PhaseUninitialized`, return `-32600` (`"ACP v2 connections may only be initialized once"`).
       * If `req.ProtocolVersion != 2`, return `-32602` (`"Invalid params"`, data: `{"expectedProtocolVersion": 2, "receivedProtocolVersion": req.ProtocolVersion}`).
       * Sets phase to `PhaseInitializing`.
     * `Complete(resp schema.InitializeResponse) error`:
       * If phase $\ne$ `PhaseInitializing`, return `-32600`.
       * If `resp.ProtocolVersion != 2`, return `-32600` (`"Mismatched initialize response protocol version"`).
       * Sets phase to `PhaseInitialized` and closes `ready` channel.
     * `Fail(err error)`: Sets phase to `PhaseFailed`, records failure, closes `ready` channel.
     * `Require(ctx context.Context, method string) error`:
       * If `PhaseInitialized`: return `nil`.
       * If `PhaseInitializing`: block on `ready` channel or `ctx.Done()`. Return `nil` if phase became `PhaseInitialized`.
       * If `PhaseUninitialized`: return `-32600` (`"ACP v2 connection must be initialized before " + method`).
* **Acceptance Criteria**:
  * Unit tests verify all 4 phases and error code `-32602` on mismatched version.
  * Concurrent calls during initialization block and unblock simultaneously upon completion.

---

## Epic 3: Pure ACP v2 Agent & Client Interfaces and Dispatch (`pkg/acp`)

Replace the v1 agent/client methods with spec-compliant v2 contracts.

### Task 3.1: Clean ACP v2 `Agent` & `Client` Interfaces [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/acp/agent.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/agent.go)
  * [apps/acp-sdk/pkg/acp/client.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/client.go)
* **Python Equivalent**:
  * `python-sdk/src/acp/experimental/v2/interfaces.py` (`class Agent`, `class Client`)
* **Go Skills Applied**:
  * `go-interfaces`: Segregate methods cleanly; implement `UnimplementedAgent` and `UnimplementedClient`.
  * `go-context`: Context always first argument.
* **Specification Details**:
  1. `Agent` Interface:
     ```go
     type Agent interface {
         Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error)
         Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error)
         Logout(ctx context.Context, req schema.LogoutAuthRequest) (*schema.LogoutAuthResponse, error)
         ListProviders(ctx context.Context, req schema.ListProvidersRequest) (*schema.ListProvidersResponse, error)
         SetProvider(ctx context.Context, req schema.SetProviderRequest) (*schema.SetProviderResponse, error)
         DisableProvider(ctx context.Context, req schema.DisableProviderRequest) (*schema.DisableProviderResponse, error)
         NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error)
         ListSessions(ctx context.Context, req schema.ListSessionsRequest) (*schema.ListSessionsResponse, error)
         DeleteSession(ctx context.Context, req schema.DeleteSessionRequest) (*schema.DeleteSessionResponse, error)
         ForkSession(ctx context.Context, req schema.ForkSessionRequest) (*schema.ForkSessionResponse, error)
         ResumeSession(ctx context.Context, req schema.ResumeSessionRequest) (*schema.ResumeSessionResponse, error)
         CloseSession(ctx context.Context, req schema.CloseSessionRequest) (*schema.CloseSessionResponse, error)
         SetConfigOption(ctx context.Context, req schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error)
         Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error)
         CancelSession(ctx context.Context, notif schema.CancelSessionNotification) error
         McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error)
         NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error
         StartNes(ctx context.Context, req schema.StartNesRequest) (*schema.StartNesResponse, error)
         SuggestNes(ctx context.Context, req schema.SuggestNesRequest) (*schema.SuggestNesResponse, error)
         AcceptNes(ctx context.Context, notif schema.AcceptNesNotification) error
         RejectNes(ctx context.Context, notif schema.RejectNesNotification) error
         CloseNes(ctx context.Context, req schema.CloseNesRequest) (*schema.CloseNesResponse, error)
         DidOpen(ctx context.Context, notif schema.DidOpenDocumentNotification) error
         DidChange(ctx context.Context, notif schema.DidChangeDocumentNotification) error
         DidClose(ctx context.Context, notif schema.DidCloseDocumentNotification) error
         DidSave(ctx context.Context, notif schema.DidSaveDocumentNotification) error
         DidFocus(ctx context.Context, notif schema.DidFocusDocumentNotification) error
         ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
         ExtNotification(ctx context.Context, method string, params json.RawMessage) error
     }
     ```
  2. `Client` Interface:
     ```go
     type Client interface {
         RequestPermission(ctx context.Context, req schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error)
         SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error
         ConnectMcp(ctx context.Context, req schema.ConnectMcpRequest) (*schema.ConnectMcpResponse, error)
         McpMessage(ctx context.Context, req schema.MessageMcpRequest) (any, error)
         NotifyMcp(ctx context.Context, notif schema.MessageMcpNotification) error
         DisconnectMcp(ctx context.Context, req schema.DisconnectMcpRequest) (*schema.DisconnectMcpResponse, error)
         CreateElicitation(ctx context.Context, req schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error)
         CompleteElicitation(ctx context.Context, notif schema.CompleteElicitationNotification) error
         ExtMethod(ctx context.Context, method string, params json.RawMessage) (any, error)
         ExtNotification(ctx context.Context, method string, params json.RawMessage) error
     }
     ```
  3. `UnimplementedAgent` and `UnimplementedClient` stubs:
     * Unimplemented requests return `connection.ErrMethodNotFound` (`-32601`).
     * Unimplemented notifications return `nil` (ignored without error, per spec).
* **Acceptance Criteria**:
  * All legacy methods (`ReadTextFile`, `CreateTerminal`, etc.) are removed.
  * Structs embedding `UnimplementedAgent` satisfy `Agent` at compile time.

---

### Task 3.2: ACP v2 Method Router & Dispatcher [COMPLETED]
* **Target Files**:
  * `apps/acp-sdk/pkg/acp/router.go` (new)
  * [apps/acp-sdk/pkg/acp/agent.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/agent.go)
  * [apps/acp-sdk/pkg/acp/client.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/client.go)
* **Python Equivalent**:
  * `python-sdk/src/acp/experimental/v2/_router.py` (`MethodRouter`)
  * `python-sdk/tests/test_v2_routing.py`
  * `python-sdk/tests/test_v2_runtime.py::test_extension_and_notification_names_are_explicit`
* **Go Skills Applied**:
  * `go-control-flow`: Use clean type switches / table lookups.
  * `go-error-handling`: Return proper JSON-RPC error codes.
* **Specification Details**:
  1. Method Dispatch:
     * Check `initializationState.Require(ctx, method)` before executing any handler.
     * Special case: method `"initialize"` triggers `initializationState.Begin()`. If handler succeeds, trigger `Complete()`; if handler fails, trigger `Fail()`.
  2. Extension Methods:
     * If `strings.HasPrefix(method, "_")`: route to `ExtMethod` or `ExtNotification`.
     * If an unrecognized method does NOT start with `_`: return `-32601` (`MethodNotFound`).
  3. Notifications:
     * Notifications must never return error responses across the wire.
* **Acceptance Criteria**:
  * Calling `"session/new"` before `"initialize"` returns error code `-32600`.
  * Extension call `"_vendor/status"` routes to `ExtMethod`.
  * Non-extension unknown call `"vendor/status"` returns error code `-32601`.

---

## Epic 4: Streaming Prompt & Session Updates Engine

### Task 4.1: Decoupled Prompt & Session Update Flow [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/acp/client.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/client.go)
  * [apps/acp-sdk/pkg/acp/agent.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/agent.go)
  * [apps/acp-sdk/pkg/acp/acp_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/acp_test.go)
* **Python Equivalent**:
  * `python-sdk/tests/test_v2_runtime.py::test_session_updates_are_delivered_independently_from_prompt`
  * `python-sdk/tests/test_v2_runtime.py::test_notice_and_compaction_updates_reach_client`
* **Go Skills Applied**:
  * `go-concurrency`: Decouple response delivery from asynchronous update notification loops.
  * `go-channel`: Optional event channel subscriber for clients to consume updates in real time.
* **Specification Details**:
  1. Remove legacy `sessionUpdateTracker.wait()` from `ClientSideConnection.Prompt`.
  2. `ClientSideConnection.Prompt` sends `session/prompt` and immediately unmarshals and returns `*schema.PromptResponse{MessageID: ...}` once the agent accepts it.
  3. Streaming `session/update` notifications are received independently by the client's `SessionUpdate` handler.
  4. Provide helper `clientConn.SubscribeUpdates(sessionID string) (<-chan schema.SessionUpdate, func())` so clients can easily stream updates in a for-select loop.
* **Acceptance Criteria**:
  * In integration test: `clientConn.Prompt()` completes while the agent continues streaming updates in background.
  * Client receives all chunks, tool calls, and final `StateUpdate{State: "idle", StopReason: "end_turn"}`.

---

## Epic 5: Runnable End-to-End Examples (`examples/`)

Build working, non-mocked examples demonstrating end-to-end ACP v2 parity with the Python SDK.

### Task 5.1: Go `EchoAgent` [COMPLETED]
* **Target Files**:
  * `apps/acp-sdk/examples/echo-agent/main.go` (new)
* **Python Equivalent**:
  * `python-sdk/examples/echo_agent.py`
* **Go Skills Applied**:
  * `go-packages`: Placed in dedicated directory with executable `main` package.
  * `go-context`: Respect context cancellation on signals.
* **Specification Details**:
  1. Implements `acp.Agent` and `acp.AgentConnector`.
  2. In `Initialize`: returns `ProtocolVersion = 2`, agent info `name: "go-echo-agent"`.
  3. In `NewSession`: generates session UUID, returns `NewSessionResponse`.
  4. In `Prompt`:
     * Generates a unique message ID (e.g. `msg-<uuid>`).
     * Emits `StateUpdate{State: "running"}`.
     * Emits `UserMessageUpdate` echoing prompt.
     * Emits `AgentMessageChunk` echoing back each text block.
     * Emits `StateUpdate{State: "idle", StopReason: "end_turn"}`.
     * Returns `PromptResponse{MessageID: messageID}`.
  5. Runs via `acp.RunAgent(ctx, &EchoAgent{}, os.Stdin, os.Stdout)`.
* **Acceptance Criteria**:
  * Executable builds cleanly (`go build ./examples/echo-agent`).
  * Emits correct JSON-RPC lines on stdout when fed JSON-RPC lines on stdin.

---

### Task 5.2: Go Interactive CLI Client [COMPLETED]
* **Target Files**:
  * `apps/acp-sdk/examples/client/main.go` (new)
* **Python Equivalent**:
  * `python-sdk/examples/client.py`
* **Go Skills Applied**:
  * `go-defensive`: Ensure child process is killed and cleaned up on exit.
  * `go-logging`: Clean console formatting for user vs agent outputs.
* **Specification Details**:
  1. Spawns an agent subprocess via `transport.SpawnProcess(ctx, agentBin, args)`.
  2. Connects using `acp.ConnectToAgentWithTransport(clientImpl, procTransport)`.
  3. Executes `conn.Initialize(ctx, ...)`.
  4. Executes `conn.NewSession(ctx, ...)`.
  5. Interactive read-eval loop reading user input from stdin, calling `conn.Prompt()`, and printing streaming agent messages and tool calls in real time.
* **Acceptance Criteria**:
  * Can launch either `examples/echo-agent` or Python's `python-sdk/examples/echo_agent.py` as child process and interact end-to-end.

---

### Task 5.3: Go Duet / In-Process Runner [COMPLETED]
* **Target Files**:
  * `apps/acp-sdk/examples/duet/main.go` (new)
* **Python Equivalent**:
  * `python-sdk/examples/duet.py`
* **Go Skills Applied**:
  * `go-testing` & `go-concurrency`: Clean in-memory transport bridging.
* **Specification Details**:
  1. Creates linked `transport.NewMemoryTransportPair()`.
  2. Runs `AgentSideConnection` and `ClientSideConnection` in-process.
  3. Executes full initialization, session creation, prompt, and multi-turn stream assertions without OS pipes.
* **Acceptance Criteria**:
  * `go run ./examples/duet` exits with code 0 and logs all conversation turns.

---

## Epic 6: Cross-Language Interop Test Suite

Verify that Go and Python implementations can interoperate seamlessly.

### Task 6.1: Cross-Language Test Harness [COMPLETED]
* **Target Files**:
  * [apps/acp-sdk/pkg/acp/interop_test.go](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/interop_test.go) (new)
* **Python Equivalent**:
  * `python-sdk/examples/echo_agent.py`
  * `python-sdk/tests/real_user/`
* **Go Skills Applied**:
  * `go-testing`: Use `exec.Command` with `testing.Short()` guard.
* **Specification Details**:
  1. Test: Go Client spawns Python `echo_agent.py` via `transport.SpawnProcess`.
  2. Test: Verifies initialization handshake (`protocolVersion == 2`), session creation, prompt submission, and receiving `agent_message_chunk` echoes over stdio.
* **Acceptance Criteria**:
  * Go client successfully executes turns against Python agent with zero protocol errors.
