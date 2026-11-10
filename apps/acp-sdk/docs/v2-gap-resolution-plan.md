# ACP v2 Gap Resolution Implementation Plan & Completion Report

## 1. Executive Summary

Following a deep audit of the Go ACP SDK ([`apps/acp-sdk`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk)) against the official ACP v2 protocol specification ([`python-sdk/schema/v2/schema.json`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/python-sdk/schema/v2/schema.json) and reference implementation [`python-sdk/src/acp/experimental/v2`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/python-sdk/src/acp/experimental/v2)), four concrete gaps were identified:

1. **Gap 1: `RequestPermissionRequest` Schema Divergence**: Go implementation used legacy `toolCall` reference instead of v2 specification (`title`, `description`, polymorphic `subject`, `options`).
2. **Gap 2: Early Cancellation Window in JSON-RPC Connection**: Rapid peer cancellation (`$/cancel_request`) arriving before goroutine dispatch drops cancellations; error code was `-32000` instead of ACP standard `-32800`.
3. **Gap 3: Missing Validation & Gating on Outgoing Extensions**: `ExtMethod` and `ExtNotification` bypassed initialization state checks and allowed non-`_` prefixed names.
4. **Gap 4: Empty Response Wire Format (`null` vs `{}`)**: Handlers returning `nil` marshaled as `"result": null` instead of empty JSON object `"result": {}` required by ACP v2 schema.

All four gaps have been completely resolved and verified.

---

## 2. Implementation Summary

### Phase 1: `RequestPermissionRequest` Schema Alignment
- Added polymorphic [`schema.PermissionSubject`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions.go) interface with implementations:
  - [`schema.ToolCallPermissionSubject`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions.go) (`type="tool_call"`, `toolCall: ToolCallUpdate`)
  - [`schema.CommandPermissionSubject`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions.go) (`type="command"`, `command: string`, `cwd: string`, `toolCallId: *string`)
  - [`schema.GenericPermissionSubject`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions.go) (for custom or future extensions)
- Updated [`schema.RequestPermissionRequest`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions.go) to include `title`, `description`, `subject`, and `options` with backward-compatible support for legacy `toolCall`.
- Added unit tests in [`pkg/schema/permissions_test.go`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/schema/permissions_test.go).

### Phase 2: Thread-Safe Early Cancellation Tracking
- Fixed [`connection.CodeRequestCancelled`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/connection/errors.go) to `-32800` matching the JSON-RPC cancellation specification and ACP v2 schema.
- Added `cancelledEarly map[string]struct{}` to [`connection.Connection`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/connection/connection.go) and pre-registered cancel funcs synchronously before asynchronous dispatch.
- Added test in [`pkg/connection/connection_test.go`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/connection/connection_test.go) verifying cancellation arrives before request frame without dropped cancellation.

### Phase 3: Outgoing Extension Method Validation & State Gating
- Enforced `strings.HasPrefix(method, "_")` validation on [`ExtMethod`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/client.go) and [`ExtNotification`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/client.go) in both `ClientSideConnection` and `AgentSideConnection`.
- Enforced `initState.Require(ctx, method)` gating across all extension methods.
- Updated dispatch tests in [`pkg/acp/acp_test.go`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/acp_test.go).

### Phase 4: Wire Normalization for Empty Response Methods
- Added `makeEmptyMethodHandler` and `isNil` reflection helper in [`pkg/acp/router.go`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/router.go).
- Registered all 8 empty-response ACP v2 methods (`auth/login`, `auth/logout`, `providers/set`, `providers/disable`, `session/delete`, `session/close`, `nes/close`, `mcp/disconnect`) to return `{}` when handler returns `nil, nil`.
- Added wire verification test `TestEmptyResponseWireFormat` in [`pkg/acp/acp_test.go`](file:///home/jarl-charles/PycharmProjects/gogo_agent_harness/apps/acp-sdk/pkg/acp/acp_test.go).

---

## 3. Verification Matrix

| Test Suite | Package | Status | Duration |
|---|---|---|---|
| Schema & Fixtures | `apps/acp-sdk/pkg/schema` | PASS | 0.007s |
| Concurrency & JSON-RPC | `apps/acp-sdk/pkg/connection` | PASS | 0.104s |
| ACP v2 Router & Lifecycle | `apps/acp-sdk/pkg/acp` | PASS | 0.963s |
| Python Echo Interop | `apps/acp-sdk/pkg/acp` | PASS | 0.59s |
| Go Echo Interop | `apps/acp-sdk/pkg/acp` | PASS | 0.24s |
| Static Analysis (`go vet`) | All packages | CLEAN | 0.0s |
