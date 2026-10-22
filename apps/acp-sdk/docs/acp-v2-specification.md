# Agent Client Protocol (ACP) v2 Specification

## 1. Overview and Protocol Tenets

The **Agent Client Protocol (ACP) v2** standardizes bidirectional communication between code editors/IDEs (Clients) and AI coding agents (Agents). It is modeled on JSON-RPC 2.0, providing transport-agnostic framing, structured capability negotiation, decoupled event streaming, and cooperative cancellation.

### 1.1 Key Protocol Attributes
* **Protocol Version**: Numeric integer `2` (`refs/tags/schema-v2.0.0-alpha.5`).
* **Base Wire Protocol**: [JSON-RPC 2.0 Specification](https://www.jsonrpc.org/specification).
* **Transport Framing**: Newline-delimited JSON (NDJSON) over standard I/O byte streams (local agent subprocess) or message-level frames (WebSocket, HTTP/SSE, in-memory channels).
* **Text Encoding**: UTF-8. Default user-facing text formatting is CommonMark Markdown.
* **Character Encodings & Positions**: Zero-based line numbers and UTF-16 character offsets (matching Language Server Protocol conventions).

---

## 2. Transport Layer and Message Framing

### 2.1 NDJSON Wire Framing
When communicating over byte streams (such as `stdin`/`stdout` or sockets), each JSON-RPC 2.0 message must be serialized as a single line terminated by a newline (`\n` or `\r\n`).
* **Frame Boundary**: `\n`. Blank lines (containing only whitespace) are ignored.
* **Maximum Buffer Limit**: Standard default is **50 MiB** (`52,428,800` bytes) to accommodate large context payloads, diffs, image blocks, and embedded audio.
* **Flushing**: Every frame written to the underlying stream must be flushed immediately.

### 2.2 JSON-RPC 2.0 Message Forms
Every message on the wire has `"jsonrpc": "2.0"` and matches one of four schemas:

1. **Request**:
   ```json
   {
     "jsonrpc": "2.0",
     "id": 1,
     "method": "session/new",
     "params": { "cwd": "/home/user/project" }
   }
   ```
2. **Success Response**:
   ```json
   {
     "jsonrpc": "2.0",
     "id": 1,
     "result": { "sessionId": "sess-abc123xyz" }
   }
   ```
3. **Error Response**:
   ```json
   {
     "jsonrpc": "2.0",
     "id": 1,
     "error": {
       "code": -32601,
       "message": "Method not found: session/new",
       "data": { "method": "session/new" }
     }
   }
   ```
4. **Notification** (no `id` field; no response permitted):
   ```json
   {
     "jsonrpc": "2.0",
     "method": "session/update",
     "params": {
       "sessionId": "sess-abc123xyz",
       "update": {
         "sessionUpdate": "agent_message_chunk",
         "messageId": "msg-001",
         "content": { "type": "text", "text": "Analyzing repo..." }
       }
     }
   }
   ```

---

## 3. Protocol Handshake and Initialization State Machine

ACP v2 enforces a strict initialization state machine prior to handling application traffic.

### 3.1 State Transitions
```mermaid
stateDiagram-v2
    [*] --> Uninitialized
    Uninitialized --> Initializing : Client sends "initialize" (protocolVersion == 2)
    Uninitialized --> Failed : Method called prior to initialize (-32600)
    Uninitialized --> Failed : "initialize" with protocolVersion != 2 (-32602)
    Initializing --> Initialized : Agent returns InitializeResponse (protocolVersion == 2)
    Initializing --> Failed : Agent returns protocolVersion != 2 or handler fails
    Initialized --> Closed : peer disconnects or close()
    Failed --> Closed : teardown
```

### 3.2 Invariants & Rules
1. **Uninitialized Call Gating**: Prior to successful completion of `initialize`, any request or notification sent by the peer MUST fail with JSON-RPC error code `-32600` (`Invalid Request`: `"ACP v2 connection must be initialized before <method>"`).
2. **Version Negotiation**:
   * The client initiates `initialize` with `protocolVersion: 2`.
   * If the client specifies any other version (e.g. `1`), the agent MUST reject with error code `-32602` (`Invalid Params`):
     ```json
     {
       "code": -32602,
       "message": "Invalid params",
       "data": { "expectedProtocolVersion": 2, "receivedProtocolVersion": 1 }
     }
     ```
   * If the agent returns an `InitializeResponse` where `protocolVersion != 2`, the client MUST fail initialization with `-32600` and terminate the connection.
3. **Handshake Concurrency**: If concurrent requests arrive while the connection is in the `Initializing` phase, they MUST block until initialization finishes, then proceed if successful or fail if initialization failed.
4. **Single Handshake**: An initialized connection cannot be re-initialized. Subsequent `initialize` requests return `-32600`.

---

## 4. Complete Method Catalog

### 4.1 Agent Methods (Client -> Agent)

| Method Name | Kind | Request Type | Response Type | Description |
|---|---|---|---|---|
| `initialize` | Request | `InitializeRequest` | `InitializeResponse` | Capability negotiation and version agreement |
| `auth/login` | Request | `LoginAuthRequest` | `LoginAuthResponse` | Authenticate using an advertised auth method |
| `auth/logout` | Request | `LogoutAuthRequest` | `LogoutAuthResponse` | Terminate authentication session |
| `providers/list` | Request | `ListProvidersRequest` | `ListProvidersResponse` | Query available LLM providers |
| `providers/set` | Request | `SetProviderRequest` | `SetProviderResponse` | Configure provider credentials and endpoints |
| `providers/disable` | Request | `DisableProviderRequest` | `DisableProviderResponse` | Disable a configured provider |
| `session/new` | Request | `NewSessionRequest` | `NewSessionResponse` | Create a new agent session with working directory and MCP servers |
| `session/list` | Request | `ListSessionsRequest` | `ListSessionsResponse` | Enumerate active/past sessions |
| `session/fork` | Request | `ForkSessionRequest` | `ForkSessionResponse` | Fork an existing session at a specific branch point |
| `session/resume` | Request | `ResumeSessionRequest` | `ResumeSessionResponse` | Reconnect to a session, optionally replaying history |
| `session/set_config_option`| Request | `SetSessionConfigOptionRequest` | `SetSessionConfigOptionResponse` | Set session settings (mode, model, temperature) |
| `session/prompt` | Request | `PromptRequest` | `PromptResponse` | Insert user prompt into session; returns `messageId` |
| `session/cancel` | Notification| `CancelSessionNotification` | — | Cancel ongoing prompt execution for a session |
| `session/close` | Request | `CloseSessionRequest` | `CloseSessionResponse` | Close an active session |
| `session/delete` | Request | `DeleteSessionRequest` | `DeleteSessionResponse` | Permanently delete a session and its saved state |
| `mcp/message` | Request / Notif | `MessageMcpRequest` / `MessageMcpNotification` | `any` / — | Bidirectional proxy for MCP messages |
| `nes/start` | Request | `StartNesRequest` | `StartNesResponse` | Start Next Edit Suggestion session |
| `nes/suggest` | Request | `SuggestNesRequest` | `SuggestNesResponse` | Request next-edit completions given cursor/context |
| `nes/accept` | Notification| `AcceptNesNotification` | — | Inform agent that an edit suggestion was accepted |
| `nes/reject` | Notification| `RejectNesNotification` | — | Inform agent that an edit suggestion was rejected |
| `nes/close` | Request | `CloseNesRequest` | `CloseNesResponse` | Terminate NES session |
| `document/didOpen` | Notification| `DidOpenDocumentNotification` | — | Synchronize document open event with text content |
| `document/didChange` | Notification| `DidChangeDocumentNotification`| — | Incremental or full document change delta |
| `document/didClose` | Notification| `DidCloseDocumentNotification` | — | Synchronize document closed in editor |
| `document/didSave` | Notification| `DidSaveDocumentNotification` | — | Synchronize document saved to disk |
| `document/didFocus` | Notification| `DidFocusDocumentNotification` | — | Synchronize active editor tab/cursor focus |

### 4.2 Client Methods (Agent -> Client)

| Method Name | Kind | Request Type | Response Type | Description |
|---|---|---|---|---|
| `session/request_permission` | Request | `RequestPermissionRequest` | `RequestPermissionResponse` | Prompt user for tool or command execution permission |
| `session/update` | Notification| `UpdateSessionNotification` | — | Stream conversation chunks, tool calls, and state changes |
| `mcp/connect` | Request | `ConnectMcpRequest` | `ConnectMcpResponse` | Request client to connect to an MCP server on agent's behalf |
| `mcp/message` | Request / Notif | `MessageMcpRequest` / `MessageMcpNotification` | `any` / — | Relay MCP requests or notifications to the client |
| `mcp/disconnect` | Request | `DisconnectMcpRequest` | `DisconnectMcpResponse` | Disconnect an active client-side MCP bridge |
| `elicitation/create` | Request | `CreateElicitationRequest` | `CreateElicitationResponse` | Request structured user input (form, URL, modal) |
| `elicitation/complete` | Notification| `CompleteElicitationNotification` | — | Signal completion or cancellation of elicitation |

### 4.3 Protocol Methods & Extensions
* **`$/cancel_request`** (Notification):
  Peer sends `{"jsonrpc": "2.0", "method": "$/cancel_request", "params": {"requestId": <id>}}` to abort in-flight execution of a request before or during its handler run.
* **Extension Methods**:
  Any method starting with an underscore (`_`) is reserved for custom vendor extensions (e.g. `_vendor/custom_action`). Non-underscored custom methods are prohibited.

---

## 5. The ACP v2 Decoupled Prompt & Session Update Lifecycle

A fundamental architectural change in ACP v2 is that **`session/prompt` is non-blocking and decoupled from response completion**.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant Client
    participant Agent

    User->>Client: Enter prompt "Implement auth router"
    Client->>Agent: Request: session/prompt { sessionId: "s1", prompt: [...] }
    Agent-->>Client: Response: { messageId: "msg-user-1" }
    Note over Client,Agent: Prompt is accepted into the session.

    Agent->>Client: Notification: session/update (state_update: running)
    Agent->>Client: Notification: session/update (user_message echo)
    Agent->>Client: Notification: session/update (agent_thought_chunk)
    Agent->>Client: Notification: session/update (tool_call_update: start)
    Agent->>Client: Notification: session/update (tool_call_content_chunk)
    Agent->>Client: Notification: session/update (agent_message_chunk: "Created router...")
    Agent->>Client: Notification: session/update (state_update: idle, stopReason: "end_turn")
    Client-->>User: Display turn complete
```

### 5.1 Discriminator Table for `SessionUpdate`
All `session/update` payloads contain an inner `update` object keyed by the discriminator string `"sessionUpdate"`:

| `sessionUpdate` Discriminator | Struct Name | Key Payload Fields |
|---|---|---|
| `user_message_chunk` | `UserMessageChunk` | `content` (`ContentBlock`), `_meta` |
| `user_message` | `UserMessageUpdate` | `messageId`, `content`, `_meta` |
| `agent_message_chunk` | `AgentMessageChunk` | `content` (`ContentBlock`), `_meta` |
| `agent_message` | `AgentMessageUpdate` | `messageId`, `content`, `_meta` |
| `agent_thought_chunk` | `AgentThoughtChunk` | `content` (`ContentBlock`), `_meta` |
| `agent_thought` | `AgentThoughtUpdate` | `thought`, `_meta` |
| `state_update` | `StateUpdate` | `state` (`"running"`, `"idle"`, `"requires_action"`), `stopReason` |
| `tool_call_update` | `SessionToolCallUpdate` | `toolCallId`, `title`, `kind`, `status`, `rawInput`, `content` |
| `tool_call_content_chunk` | `ToolCallContentChunkUpdate` | `toolCallId`, `content`, `_meta` |
| `terminal_update` | `SessionTerminalUpdate` | `terminalId`, `command`, `status`, `_meta` |
| `terminal_output_chunk` | `SessionTerminalOutputChunk` | `terminalId`, `output`, `_meta` |
| `plan_update` | `SessionPlanUpdate` | `planId`, `entries`, `_meta` |
| `plan_removed` | `SessionPlanRemovedUpdate` | `planId`, `_meta` |
| `available_commands_update` | `AvailableCommandsUpdate` | `commands`, `_meta` |
| `config_option_update` | `ConfigOptionUpdate` | `configOptions`, `_meta` |
| `session_info_update` | `SessionInfoUpdate` | `title`, `description`, `_meta` |
| `usage_update` | `UsageUpdate` | `usage` (`tokens`, `cost`), `_meta` |
| `notice` | `SessionNotice` | `severity` (`info`/`warning`/`error`), `title`, `description` |
| `compaction_update` | `SessionCompactionUpdate` | `compactionId`, `status`, `_meta` |
| `compaction_summary_chunk` | `SessionCompactionSummaryChunk` | `compactionId`, `content`, `_meta` |
| *(unknown)* | `OtherSessionUpdate` | Open union preserving unmapped JSON keys |

---

## 6. Error Code Reference

| Code | Standard / ACP | Constant | Meaning |
|---|---|---|---|
| `-32700` | JSON-RPC 2.0 | `CodeParseError` | Invalid JSON received by the server |
| `-32600` | JSON-RPC 2.0 | `CodeInvalidRequest` | JSON sent is not a valid Request object or connection uninitialized |
| `-32601` | JSON-RPC 2.0 | `CodeMethodNotFound` | Method does not exist or is not implemented |
| `-32602` | JSON-RPC 2.0 | `CodeInvalidParams` | Invalid method parameter(s) (e.g. wrong protocol version) |
| `-32603` | JSON-RPC 2.0 | `CodeInternalError` | Internal JSON-RPC error |
| `-32800` | ACP / LSP | `CodeRequestCancelled`| Execution cancelled via `$/cancel_request` or context timeout |
| `-32001` | ACP | `CodeAuthRequired` | Action requires active authentication (`auth/login`) |
