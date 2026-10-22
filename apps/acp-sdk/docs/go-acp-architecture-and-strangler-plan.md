# Go ACP v2 Architecture & Strangler Fig Migration Plan

## 1. Architectural Philosophy and Design Principles

This plan establishes the architecture and phased Strangler Fig migration to transition `apps/acp-sdk` from its legacy v1 draft to a production-grade, spec-compliant **Go implementation of the ACP v2 Protocol**.

### Core Tenets
1. **No Shortcuts, No Slop**: No fake routes, hardcoded mock returns, or hidden fallbacks for the sake of "passing tests". Every route and state machine must behave strictly according to the ACP v2 wire specification.
2. **Spec Compliance**: Exact parity with upstream ACP v2 schema (`schema-v2.0.0-alpha.5`) and the Python reference implementation (`acp.experimental.v2`).
3. **Go Idiomaticity & Skills Alignment**: Every package and API strictly adheres to repository Go skills (`go-packages`, `go-interfaces`, `go-error-handling`, `go-concurrency`, `go-context`, `go-functional-options`, `go-testing`).

---

## 2. Target Package Structure

The module remains `github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk` inside `apps/acp-sdk`:

```
apps/acp-sdk/
├── go.mod
├── docs/
│   ├── README.md
│   ├── acp-intro.md
│   ├── acp-v2-specification.md               # Complete ACP v2 wire specification
│   ├── v1-to-v2-migration-research.md        # Audit and delta research
│   └── go-acp-architecture-and-strangler-plan.md  # This architecture & roadmap
├── pkg/
│   ├── acp/                                  # Public top-level SDK entry points
│   │   ├── acp.go                            # RunAgent, ConnectToAgent, Options
│   │   ├── agent.go                          # Agent interface, AgentSideConnection, UnimplementedAgent
│   │   ├── client.go                         # Client interface, ClientSideConnection, UnimplementedClient
│   │   ├── initialization.go                 # InitializationState machine (uninitialized -> initialized)
│   │   ├── router.go                         # Method dispatch, unknown notification handling, extension dispatch
│   │   ├── version.go                        # ProtocolVersion = 2
│   │   └── acp_test.go                       # Round-trip integration tests
│   ├── connection/                           # Low-level JSON-RPC 2.0 protocol engine
│   │   ├── connection.go                     # Connection struct, supervisor loops, pending map, cancel tracking
│   │   ├── errors.go                         # RequestError, JSON-RPC & ACP error codes, sentinels
│   │   └── connection_test.go                # RPC lifecycle, concurrency, and $/cancel_request tests
│   ├── schema/                               # Strongly-typed ACP v2 data structures
│   │   ├── initialize.go                     # InitializeRequest (info, capabilities), InitializeResponse
│   │   ├── auth.go                           # LoginAuthRequest, LogoutAuthRequest
│   │   ├── session.go                        # NewSession, ListSessions, ResumeSession, ForkSession, CloseSession
│   │   ├── prompt.go                         # PromptRequest, PromptResponse (MessageID)
│   │   ├── updates.go                        # SessionUpdate union, polymorphic unmarshaling by sessionUpdate
│   │   ├── content.go                        # ContentBlock union (Text, Image, Audio, Resource)
│   │   ├── tools.go                          # ToolCallUpdate, ToolCallContent
│   │   ├── terminal.go                       # TerminalUpdate, TerminalOutputChunk
│   │   ├── providers.go                      # ProvidersList, ProvidersSet, ProvidersDisable
│   │   ├── mcp.go                            # ConnectMcp, DisconnectMcp, MessageMcp
│   │   ├── elicitation.go                    # Form, URL, and Custom elicitation schemas & responses
│   │   ├── nes.go                            # Next Edit Suggestions (start, suggest, accept, reject)
│   │   ├── documents.go                      # Text document synchronization notifications
│   │   ├── meta.go                           # Method name constants & metadata
│   │   └── golden_test.go                    # Golden JSON fixture round-trip validation
│   ├── transport/                            # Stream & frame transport abstractions
│   │   ├── transport.go                      # Transport interface contract, buffer constants
│   │   ├── ndjson.go                         # NDJSON byte-stream transport with line framing & limits
│   │   ├── memory.go                         # Channel-backed in-memory transport pair
│   │   ├── process.go                        # Child process spawn & stdio wiring
│   │   └── transport_test.go                 # Transport buffer & concurrency tests
│   └── task/                                 # Concurrency & lifecycle primitives
│       ├── supervisor.go                     # Goroutine supervisor with graceful shutdown & error dispatch
│       ├── sender.go                         # Serialized message sender
│       └── task_test.go                      # Task tracking and cancellation unit tests
├── examples/                                 # Real, end-to-end runnable demonstrations
│   ├── echo-agent/                           # Standalone agent binary echoing prompts via session/update
│   │   └── main.go
│   ├── client/                               # Interactive CLI client connecting to any ACP agent via stdio
│   │   └── main.go
│   └── duet/                                 # In-process or subprocess agent/client integration runner
│       └── main.go
└── testdata/
    └── golden/                               # JSON test fixtures matching ACP v2 protocol specs
```

---

## 3. Go Skills & Architectural Guidelines

### 3.1 Package Design (`go-packages`)
* **Focused Responsibility**: `schema` defines data; `transport` moves byte frames; `connection` manages JSON-RPC 2.0 semantics; `acp` exposes the high-level Agent/Client contracts.
* **No Util Packages**: No generic `util` or `helper` packages exist. Code lives in domain-specific packages.
* **Clean Exports**: Exported identifiers do not stutter (e.g. `schema.PromptRequest`, not `schema.SchemaPromptRequest`).

### 3.2 Interfaces & Composition (`go-interfaces`)
* **Accept Interfaces, Return Structs**: Connection constructors accept `transport.Transport`, `Agent`, or `Client`. Concrete `*AgentSideConnection` and `*ClientSideConnection` are returned.
* **Embedding for Forward Compatibility**: Provide `UnimplementedAgent` and `UnimplementedClient`. Implementors embed them and only override the methods they support:
  ```go
  type EchoAgent struct {
      acp.UnimplementedAgent
      conn *acp.AgentSideConnection
  }
  func (e *EchoAgent) OnConnect(conn *acp.AgentSideConnection) { e.conn = conn }
  func (e *EchoAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) { ... }
  ```
* **Interface Compliance Checks**:
  ```go
  var _ acp.Agent = (*EchoAgent)(nil)
  var _ acp.AgentConnector = (*EchoAgent)(nil)
  ```

### 3.3 Error Handling (`go-error-handling`)
* **Sentinel Errors**: Exported sentinels (`connection.ErrConnectionClosed`, `connection.ErrMethodNotFound`, `connection.ErrRequestCancelled`).
* **Typed RPC Errors**: `connection.RequestError` containing `Code`, `Message`, and `Data`.
* **Wrapping Rule**: Always wrap with `%w` for internal causality, but return structured `RequestError` across the wire.
* **Early Returns**: Check errors immediately to maintain unindented happy paths.

### 3.4 Concurrency & Context (`go-concurrency`, `go-context`)
* **Context First**: Every RPC method takes `ctx context.Context` as its first parameter.
* **Cancellation Propagation**: Cancelling a request context on the caller side automatically delivers `$/cancel_request` to the peer. Cancelling an agent session prompt triggers `session/cancel`.
* **Zero Goroutine Leaks**: All spawned goroutines are governed by `task.TaskSupervisor`. On connection shutdown, supervisor waits or cancels within a deterministic deadline.
* **Atomic State**: Connection closure and initialization state are guarded by `sync/atomic` and `sync.Mutex`.

### 3.5 Functional Options (`go-functional-options`)
* Constructors use functional options for optional configurations:
  ```go
  conn := acp.NewClientSideConnection(client, tr,
      connection.WithObserver(myObserver),
  )
  ```

---

## 4. The Strangler Fig Execution Plan

The Strangler Fig pattern allows incremental replacement of the legacy code while keeping the SDK green and verifiable at every stage.

```mermaid
gantt
    title ACP v2 Strangler Fig Migration Timeline
    dateFormat  YYYY-MM-DD
    section Phase 1: Baseline
    Fix compile errors & green build        :done, p1, 2026-10-22, 1d
    section Phase 2: Schema v2
    Align schema structs with v2 spec       :active, p2, 2026-10-23, 2d
    Polymorphic update unmarshaling         :p2b, after p2, 1d
    section Phase 3: Handshake Engine
    InitializationState machine             :p3, after p2b, 1d
    Strict version check & gating           :p3b, after p3, 1d
    section Phase 4: Core Interfaces
    V2 Agent & Client Interfaces            :p4, after p3b, 2d
    Method Router & Extension Dispatch      :p4b, after p4, 1d
    section Phase 5: Streaming Lifecycle
    Decoupled prompt & session/update flow  :p5, after p4b, 2d
    section Phase 6: Examples & Interop
    Echo Agent, CLI Client, Duet runner     :p6, after p5, 2d
    Cross-language tests (Go <-> Python)    :p6b, after p6, 1d
```

### Phase 1: Compile Baseline & Test Sanitation (COMPLETED)
* **Goal**: Eliminate all compile errors and undefined identifiers in `apps/acp-sdk/pkg`.
* **Deliverables**:
  * Aliased `DefaultMaxBufferSize` and `WithMaxBufferSize` in `pkg/transport`.
  * Added `ErrMethodNotFound` to `pkg/connection`.
  * Fixed `acp_test.go` and verified `go test ./...` exits with code 0 across all packages.

### Phase 2: Schema v2 Overhaul (`pkg/schema`)
* **Goal**: Replace all legacy v1 schemas with pure ACP v2 representations matching `python-sdk/schema/v2/schema.json`.
* **Key Tasks**:
  1. Update `initialize.go`:
     * `InitializeRequest`: Replace `ClientInfo` and `ClientCapabilities` with `Info Implementation` and `Capabilities ClientCapabilities`.
     * `InitializeResponse`: Replace `AgentInfo` and `AgentCapabilities` with `Info Implementation` and `Capabilities AgentCapabilities`.
  2. Implement `auth.go`:
     * Add `LoginAuthRequest{MethodID string}`, `LoginAuthResponse`, `LogoutAuthRequest`, `LogoutAuthResponse`.
  3. Update `prompt.go`:
     * Change `PromptResponse` to `{ MessageID string, FieldMeta map[string]any }`. Remove `StopReason` from `PromptResponse`.
  4. Expand `updates.go`:
     * Support all v2 discriminators (`state_update`, `user_message`, `agent_message`, `terminal_update`, etc.).
     * Add `StateUpdate` struct with `State: "running" | "idle" | "requires_action"` and `StopReason`.
  5. Delete deprecated files: Remove `fs.go` (direct file RPCs are gone in v2).

### Phase 3: Initialization State Machine (`pkg/acp/initialization.go`)
* **Goal**: Implement strict protocol gating prior to initialization.
* **Key Tasks**:
  1. Create `InitializationState` managing phases: `uninitialized`, `initializing`, `initialized`, `failed`.
  2. Implement `Require(method string) error`: returns `connection.NewInvalidRequestError("ACP v2 connection must be initialized before " + method)` if uninitialized.
  3. Validate `protocolVersion`:
     * In incoming `initialize` request: if `ProtocolVersion != 2`, return `connection.NewInvalidParamsError(map[string]any{"expectedProtocolVersion": 2, "receivedProtocolVersion": req.ProtocolVersion})` (error code `-32602`).
     * In client receiving `InitializeResponse`: if `resp.ProtocolVersion != 2`, fail initialization with `-32600`.
  4. Guarantee thread-safe synchronization: concurrent requests arriving while `initializing` wait for completion.

### Phase 4: V2 Agent & Client Interfaces and Router (`pkg/acp`)
* **Goal**: Refactor `Agent` and `Client` interfaces to purely represent ACP v2 methods.
* **Key Tasks**:
  1. Define pure `Agent` interface:
     * `Initialize`, `Login`, `Logout`, `ListProviders`, `SetProvider`, `DisableProvider`, `NewSession`, `ListSessions`, `DeleteSession`, `ForkSession`, `ResumeSession`, `CloseSession`, `SetConfigOption`, `Prompt`, `CancelSession`, `McpMessage`, `NotifyMcp`, `StartNes`, `SuggestNes`, `AcceptNes`, `RejectNes`, `CloseNes`, `DidOpen`, `DidChange`, `DidClose`, `DidSave`, `DidFocus`, `ExtMethod`, `ExtNotification`.
  2. Define pure `Client` interface:
     * `RequestPermission`, `SessionUpdate`, `ConnectMcp`, `McpMessage`, `NotifyMcp`, `DisconnectMcp`, `CreateElicitation`, `CompleteElicitation`, `ExtMethod`, `ExtNotification`.
  3. Implement `UnimplementedAgent` and `UnimplementedClient` returning `connection.ErrMethodNotFound` for requests, and no-op for notifications.
  4. Build `MethodRouter`:
     * Dispatches method by name.
     * Unimplemented notifications are ignored silently without error.
     * Extension methods starting with `_` route to `ExtMethod`/`ExtNotification`. Non-underscored unknown methods return `MethodNotFound` (`-32601`).

### Phase 5: Streaming Prompt & Session Updates Engine
* **Goal**: Wire up realistic, asynchronous conversation streaming.
* **Key Tasks**:
  1. `client.Prompt()` sends `session/prompt` and returns `*schema.PromptResponse` immediately upon agent acceptance.
  2. `agent.Prompt()` receives user prompt, returns `PromptResponse{MessageID: uuid}`, and streams progress via `agentConn.SessionUpdate()`.
  3. Provide client helper listeners or subscription channels so client applications can cleanly consume streaming `SessionUpdate` events as they arrive.

### Phase 6: Real End-to-End Examples (`examples/`)
* **Goal**: Working, runnable examples matching Python parity with zero fake stamping.
* **Key Tasks**:
  1. `examples/echo-agent`:
     * Connects via stdio (`acp.RunAgent(ctx, &EchoAgent{}, os.Stdin, os.Stdout)`).
     * On `session/prompt`: returns message ID, emits `agent_message_chunk` echoing user text, and ends with `state_update: idle` (`stopReason: "end_turn"`).
  2. `examples/client`:
     * CLI client that spawns an agent subprocess (e.g. `python-sdk/examples/echo_agent.py` or Go `echo-agent`).
     * Performs `initialize`, creates `session/new`, accepts user console input, streams responses, and cleanly shuts down.
  3. `examples/duet`:
     * Spawns client and agent connected via `transport.NewMemoryTransportPair()` or stdio pipe, verifying full bidirectional prompt/update roundtrip.

---

## 5. Acceptance Checklist for Subsequent Sessions

Each subsequent session should check off these criteria sequentially:

- [x] **Milestone 0**: Fix current compilation errors and pass `go test ./...` (Done).
- [ ] **Milestone 1**: `pkg/schema` fully updated to ACP v2. Golden tests pass for all v2 fixtures.
- [ ] **Milestone 2**: `InitializationState` implemented with unit tests proving `-32602` for mismatched version and `-32600` for pre-init calls.
- [ ] **Milestone 3**: `pkg/acp` Agent & Client interfaces updated to pure v2. Legacy v1 methods purged.
- [ ] **Milestone 4**: Streaming `SessionUpdate` round-trip test passes over in-memory transport.
- [ ] **Milestone 5**: `examples/echo-agent` and `examples/client` built, runnable from shell, interacting cleanly without errors.
- [ ] **Milestone 6**: Cross-language test: Go Client successfully executes prompt against Python `echo_agent.py`.
