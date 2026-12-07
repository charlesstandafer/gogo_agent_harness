# Gogo Agent Harness

A modular Go monorepo combining a spec-compliant **Agent Client Protocol (ACP v2) SDK**, a **FreeHand-inspired "no-harness" agent engine + ACP bridge**, and a **Bubble Tea TUI**.

> [!IMPORTANT]
> **Status & Disclaimer:** This repository is under active development. **Prebuilt binaries and full TUI agent orchestration will be published once `apps/tui` integrates the `apps/noharness` bridge and harness.** Today, `apps/tui` is an ACP Registry browser, and `apps/noharness` is validated end-to-end through its lightweight CLI (`cmd/noharness`).

> [!WARNING]
> **Security Model:** Following the [FreeHand](https://github.com/microsoft/FreeHand) "no-harness" design, `apps/noharness` gives the model a single `bash` tool that runs with your user permissions and **no approval prompt by default** (`--ask_permissions=false`). Run inside a container or VM for untrusted repositories, and treat `noharness acp` as a local stdio process for trusted clients only.

---

## Workspace Layout

```
gogo_agent_harness/
├── go.work                      # Multi-module Go workspace
└── apps/
    ├── acp-sdk/                 # Go ACP v2 SDK (schema, connection, transport, agent/client, registry)
    │   └── docs/README.md
    ├── noharness/               # FreeHand-style Go no-harness SDK, ACP v2 bridge & validation CLI
    │   ├── pkg/session/         # Persistent sessions, self-editable transcript.json + rollback, journal
    │   ├── pkg/shell/           # Single bash tool (Setpgid process-group isolation, streaming, spill)
    │   ├── pkg/meter/           # Token/cache accounting, USD cost table, per-turn status line
    │   ├── pkg/provider/        # Provider interface, OpenAI-compatible SSE client & FakeProvider
    │   ├── pkg/harness/         # Minimal ReAct engine (~200-word prompt, EventSink, steering)
    │   ├── pkg/bridge/          # ACP v2 Agent, Unix-socket MCP proxy (zero tool bloat) & ACP Client
    │   ├── cmd/noharness/       # Validation CLI (`acp`, `run`, `client`, `mcp`)
    │   └── docs/parity-checklist.md
    └── tui/                     # Bubble Tea TUI for browsing the ACP Registry (bridge integration next)
        └── README.md
```

---

## Getting Started

### Prerequisites

- **Go 1.27+** (matching `go.work`)
- **Optional (for live ACP & MCP tests):** Node.js / `npx` (e.g., `@github/copilot` with `--acp` and `@modelcontextprotocol/server-everything`)

### 1. Run Unit & Race Tests

```bash
# Test the ACP v2 SDK
cd apps/acp-sdk && go test -race ./pkg/...

# Test the no-harness SDK and ACP v2 bridge
cd ../noharness && go test -race ./...
```

### 2. Build the Validation CLI (`noharness`)

```bash
cd apps/noharness
go build -o ./bin/noharness ./cmd/noharness
```

### 3. Run Offline End-to-End Checks (No API Key Required)

```bash
# Run a direct no-harness turn with the scripted demo provider
./bin/noharness run --fake_demo --prompt "hello"

# Spawn `noharness acp --fake_demo` over stdio and exercise the full ACP v2 loop
# Writes granular report.json, events.jsonl, and wire.jsonl logs to ./logs/self-e2e
./bin/noharness client --self --model gpt-6-astra --effort low \
  --prompt "run demo" \
  --log_dir ./logs/self-e2e
```

### 4. Test MCP Flowing Through ACP (`@modelcontextprotocol/server-everything`)

```bash
# Through the no-harness private Unix-socket MCP proxy (zero LLM tool-schema bloat)
./bin/noharness client --self \
  --mcp_stdio "everything=npx -y @modelcontextprotocol/server-everything" \
  --prompt "test mcp" \
  --log_dir ./logs/self-mcp
```

### 5. Connect to a Live External ACP Agent (Example: GitHub Copilot CLI)

```bash
# Discover models and config options exposed by the ACP server
./bin/noharness client \
  --binary npx \
  --args "-y @github/copilot --acp" \
  --list_models

# Run a single turn with model/effort selection, MCP attached, and granular logging
./bin/noharness client \
  --binary npx \
  --args "-y @github/copilot --acp" \
  --mcp_stdio "everything=npx -y @modelcontextprotocol/server-everything" \
  --model gpt-6-luna \
  --effort low \
  --prompt "Use the everything MCP server's echo tool with 'hello' and reply with its output." \
  --log_dir ./logs/copilot-mcp
```

### 6. Run Against an OpenAI-Compatible Endpoint

```bash
export OPENAI_API_KEY="your-key"

# Direct headless turn
./bin/noharness run \
  --api_base https://api.openai.com/v1 \
  --model gpt-6-astra \
  --prompt "Summarize the files in this directory."

# Or serve as an ACP v2 agent over stdio for editors / ACP clients
./bin/noharness acp --model gpt-6-astra
```

### 7. Launch the ACP Registry TUI (Preview)

```bash
go run ./apps/tui/cmd/tui
```

---

## Documentation

- [ACP Go SDK Documentation](apps/acp-sdk/docs/README.md)
- [FreeHand Parity Checklist](apps/noharness/docs/parity-checklist.md)
- [TUI Documentation](apps/tui/README.md)

---

## License

MIT. See [LICENSE](LICENSE).
