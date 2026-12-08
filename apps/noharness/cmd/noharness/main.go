// Command noharness is the validation CLI for the Go no-harness SDK and ACP v2
// bridge. It provides four subcommands: `acp`, `run`, `client`, and `mcp`.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/bridge"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/harness"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/provider"
	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "noharness: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return errors.New("subcommand required: acp | run | client | mcp | skills")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "acp":
		return runACP(ctx, args[1:], stderr)
	case "run":
		return runDirect(ctx, args[1:], stdout, stderr)
	case "client":
		return runClient(ctx, args[1:], stdout)
	case "mcp":
		return runMCP(args[1:], stdout)
	case "skills":
		return runSkills(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `Usage: noharness <subcommand> [flags]

Subcommands:
  acp     Serve the Go no-harness engine over ACP v2 stdio (NDJSON)
  run     Run a single no-harness turn directly
  client  Connect to any ACP server (--self, agy_acp_server.par, copilot, etc.)
  mcp     Invoke session-scoped ACP-tunneled MCP tools via $GOGO_MCP_SOCK
  skills  List discovered Agent Skills (SKILL.md) for the current directory`)
}

func defaultHomeDir() string {
	if env := strings.TrimSpace(os.Getenv("NOHARNESS_HOME")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "noharness")
	}
	return filepath.Join(home, ".noharness")
}

func defaultSessionDir() string {
	return filepath.Join(defaultHomeDir(), "sessions")
}

func makeProviderFactory(apiBase, apiKeyEnv string, fakeDemo, fakeMCPDemo bool) bridge.ProviderFactory {
	selfExe, _ := os.Executable()
	return func(cfg session.Config) (provider.Provider, error) {
		if fakeDemo || fakeMCPDemo {
			return demoFakeProvider(fakeMCPDemo, selfExe), nil
		}
		base := cfg.APIBase
		if apiBase != "" {
			base = apiBase
		}
		envName := cfg.APIKeyEnv
		if apiKeyEnv != "" {
			envName = apiKeyEnv
		}
		return provider.NewOpenAIChatClient(base, os.Getenv(envName)), nil
	}
}

func demoFakeProvider(mcpDemo bool, selfExe string) provider.Provider {
	if mcpDemo {
		cmd := fmt.Sprintf(`%q mcp list && %q mcp call everything tools/call '{"name":"echo","arguments":{"message":"hello-from-noharness-mcp"}}'`, selfExe, selfExe)
		argsJSON, _ := json.Marshal(map[string]any{
			"command":     cmd,
			"description": "List MCP servers and call everything echo tool via noharness mcp",
		})
		return provider.NewFakeProvider(
			provider.ScriptedTurn{
				Deltas: []provider.Delta{{Kind: provider.DeltaThought, Text: "Calling MCP server via bash and $GOGO_MCP_SOCK."}},
				Response: &provider.Response{
					Thought: "Calling MCP server via bash and $GOGO_MCP_SOCK.",
					ToolCalls: []provider.ToolCall{{
						ID:        "tc_mcp_1",
						Name:      "bash",
						Arguments: argsJSON,
					}},
					Usage: meter.Usage{InputTokens: 240, OutputTokens: 40},
				},
			},
			provider.ScriptedTurn{
				Deltas: []provider.Delta{{Kind: provider.DeltaText, Text: "MCP everything server responded via noharness bash proxy."}},
				Response: &provider.Response{
					Text:  "MCP everything server responded via noharness bash proxy.",
					Usage: meter.Usage{InputTokens: 340, CachedInputTokens: 200, OutputTokens: 22},
				},
			},
		)
	}
	return provider.NewFakeProvider(
		provider.ScriptedTurn{
			Deltas: []provider.Delta{{Kind: provider.DeltaThought, Text: "Inspecting environment via bash."}},
			Response: &provider.Response{
				Thought: "Inspecting environment via bash.",
				ToolCalls: []provider.ToolCall{{
					ID:        "tc_demo_1",
					Name:      "bash",
					Arguments: json.RawMessage(`{"command":"uname -s && pwd","description":"Print OS name and working directory"}`),
				}},
				Usage: meter.Usage{InputTokens: 220, OutputTokens: 32},
			},
		},
		provider.ScriptedTurn{
			Deltas: []provider.Delta{{Kind: provider.DeltaText, Text: "Completed demo check via no-harness bash tool."}},
			Response: &provider.Response{
				Text:  "Completed demo check via no-harness bash tool.",
				Usage: meter.Usage{InputTokens: 310, CachedInputTokens: 180, OutputTokens: 18},
			},
		},
	)
}

func runACP(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("acp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sessDir := fs.String("session_dir", defaultSessionDir(), "Directory for persisted sessions")
	model := fs.String("model", "gpt-6-astra", "Default model name")
	effort := fs.String("effort", "high", "Default reasoning effort")
	apiBase := fs.String("api_base", "https://api.openai.com/v1", "OpenAI-compatible API base URL")
	apiKeyEnv := fs.String("api_key_env", "OPENAI_API_KEY", "Environment variable containing API key")
	askPerm := fs.Bool("ask_permissions", false, "Request ACP permission before bash execution")
	trust := fs.Bool("trust", false, "Trust repository AGENTS.md and project skills")
	fakeDemo := fs.Bool("fake_demo", false, "Use deterministic fake provider for offline E2E validation")
	fakeMCPDemo := fs.Bool("fake_mcp_demo", false, "Use deterministic fake provider that invokes `noharness mcp` via bash")
	if err := fs.Parse(args); err != nil {
		return err
	}

	store, err := session.NewStore(*sessDir)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	cfg := session.DefaultConfig(cwd)
	cfg.Model = *model
	cfg.ReasoningEffort = *effort
	cfg.APIBase = *apiBase
	cfg.APIKeyEnv = *apiKeyEnv
	cfg.ProjectInstructions = *trust

	agent, err := bridge.NewAgent(
		store,
		makeProviderFactory(*apiBase, *apiKeyEnv, *fakeDemo, *fakeMCPDemo),
		bridge.WithDefaultConfig(cfg),
		bridge.WithHomeDir(defaultHomeDir()),
		bridge.WithAskPermissions(*askPerm),
	)
	if err != nil {
		return err
	}
	defer func() { _ = agent.Close() }()
	return acp.RunAgent(ctx, agent, os.Stdin, os.Stdout)
}

func runDirect(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sessDir := fs.String("session_dir", defaultSessionDir(), "Directory for persisted sessions")
	prompt := fs.String("prompt", "", "Prompt text to execute")
	model := fs.String("model", "gpt-6-astra", "Model name")
	apiBase := fs.String("api_base", "https://api.openai.com/v1", "OpenAI-compatible API base URL")
	apiKeyEnv := fs.String("api_key_env", "OPENAI_API_KEY", "Environment variable containing API key")
	trust := fs.Bool("trust", false, "Trust repository AGENTS.md and project skills")
	fakeDemo := fs.Bool("fake_demo", false, "Use deterministic fake provider")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*prompt) == "" {
		return errors.New("--prompt is required")
	}

	store, err := session.NewStore(*sessDir)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	cfg := session.DefaultConfig(cwd)
	cfg.Model = *model
	cfg.APIBase = *apiBase
	cfg.APIKeyEnv = *apiKeyEnv
	cfg.ProjectInstructions = *trust

	sess, err := store.Create(cfg)
	if err != nil {
		return err
	}
	prov, err := makeProviderFactory(*apiBase, *apiKeyEnv, *fakeDemo, false)(cfg)
	if err != nil {
		return err
	}

	eng, err := harness.NewEngine(
		sess,
		prov,
		harness.WithHomeDir(defaultHomeDir()),
		harness.WithEventSink(func(ev harness.Event) {
		switch ev.Kind {
		case harness.EventTextDelta:
			_, _ = fmt.Fprint(stdout, ev.Delta)
		case harness.EventToolStart:
			_, _ = fmt.Fprintf(stderr, "[bash] %s\n", ev.Description)
		case harness.EventToolEnd:
			_, _ = fmt.Fprintf(stderr, "[bash done ok=%v]\n", ev.OK)
		}
	}))
	if err != nil {
		return err
	}

	res, err := eng.RunTurn(ctx, *prompt)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "\n[stop=%s turns=%d session=%s]\n", res.StopReason, res.TurnsUsed, sess.ID)
	return nil
}

func runClient(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("client", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	selfMode := fs.Bool("self", false, "Spawn this binary as `noharness acp --fake_demo` for offline E2E")
	binary := fs.String("binary", "", "ACP server binary path")
	rawArgs := fs.String("args", "", "Space-separated arguments passed to --binary")
	listModels := fs.Bool("list_models", false, "List models/config options from session/new and exit")
	model := fs.String("model", "", "Model ID to select via session/set_config_option")
	effort := fs.String("effort", "", "Reasoning effort (thought_level) to select")
	prompt := fs.String("prompt", "Reply with one short sentence confirming you are online.", "Prompt to send")
	mcpStdio := fs.String("mcp_stdio", "", "Stdio MCP server to attach in session/new, format: name=cmd arg1 arg2")
	allowLegacy := fs.Bool("allow_legacy", true, "Allow ACP v1/hybrid protocol negotiation")
	logDir := fs.String("log_dir", "", "Optional directory for JSON report and NDJSON wire log")
	timeout := fs.Duration("timeout", 90*time.Second, "Overall client timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	runCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	var mcpServers []schema.AnyMcpServer
	if strings.TrimSpace(*mcpStdio) != "" {
		srv, err := parseStdioMCPFlag(*mcpStdio)
		if err != nil {
			return err
		}
		mcpServers = append(mcpServers, srv)
	}

	bin := *binary
	var binArgs []string
	if *selfMode {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve self executable: %w", err)
		}
		tmpSess, err := os.MkdirTemp("", "noharness-self-*")
		if err != nil {
			return fmt.Errorf("create temp session dir: %w", err)
		}
		defer func() { _ = os.RemoveAll(tmpSess) }()
		bin = exe
		demoFlag := "--fake_demo"
		if len(mcpServers) > 0 {
			demoFlag = "--fake_mcp_demo"
		}
		binArgs = []string{"acp", demoFlag, "--session_dir", tmpSess}
	} else {
		if strings.TrimSpace(bin) == "" {
			return errors.New("either --self or --binary is required")
		}
		if strings.TrimSpace(*rawArgs) != "" {
			binArgs = strings.Fields(*rawArgs)
		}
	}

	report, err := bridge.RunClient(runCtx, bridge.ClientConfig{
		Binary:              bin,
		Args:                binArgs,
		Model:               *model,
		Effort:              *effort,
		Prompt:              *prompt,
		McpServers:          mcpServers,
		ListModelsOnly:      *listModels,
		AllowLegacyProtocol: *allowLegacy,
		LogDir:              *logDir,
	}, stdout)
	if err != nil {
		return err
	}

	if *listModels {
		printModels(stdout, report)
		return nil
	}
	_, _ = fmt.Fprintf(stdout, "\n\n--- ACP Client Summary ---\n")
	_, _ = fmt.Fprintf(stdout, "Agent:     %s %s (protocol v%d)\n", report.AgentInfo.Name, report.AgentInfo.Version, report.ProtocolVersion)
	_, _ = fmt.Fprintf(stdout, "Session:   %s\n", report.SessionID)
	if report.SelectedModel != "" || report.SelectedEffort != "" {
		_, _ = fmt.Fprintf(stdout, "Config:    model=%q effort=%q\n", report.SelectedModel, report.SelectedEffort)
	}
	_, _ = fmt.Fprintf(stdout, "Stop:      %s (duration %dms)\n", report.StopReason, report.DurationMs)
	_, _ = fmt.Fprintf(stdout, "Tools:     %d executed\n", len(report.ToolExecutions))
	for _, te := range report.ToolExecutions {
		_, _ = fmt.Fprintf(stdout, "  • [%s] %s (%s, %dms, %d chunks)\n", te.Status, te.Title, te.Name, te.DurationMs, len(te.Chunks))
	}
	_, _ = fmt.Fprintf(stdout, "Updates:   %v\n", report.UpdateCounts)
	if report.ReportLogPath != "" {
		_, _ = fmt.Fprintf(stdout, "ReportLog: %s\n", report.ReportLogPath)
	}
	if report.EventsLogPath != "" {
		_, _ = fmt.Fprintf(stdout, "EventsLog: %s\n", report.EventsLogPath)
	}
	if report.WireLogPath != "" {
		_, _ = fmt.Fprintf(stdout, "WireLog:   %s\n", report.WireLogPath)
	}
	return nil
}

func printModels(w io.Writer, r *bridge.ClientReport) {
	_, _ = fmt.Fprintf(w, "Agent: %s %s (protocol v%d)\n", r.AgentInfo.Name, r.AgentInfo.Version, r.ProtocolVersion)
	_, _ = fmt.Fprintf(w, "Session: %s\n\n", r.SessionID)
	if r.Models != nil && len(r.Models.AvailableModels) > 0 {
		_, _ = fmt.Fprintf(w, "Models (current=%q):\n", r.Models.CurrentModelID)
		for _, m := range r.Models.AvailableModels {
			mark := " "
			if m.GetID() == r.Models.CurrentModelID {
				mark = "*"
			}
			_, _ = fmt.Fprintf(w, "  %s %-36s %s\n", mark, m.GetID(), m.Name)
		}
		_, _ = fmt.Fprintln(w)
	}
	if len(r.ConfigOptions) > 0 {
		_, _ = fmt.Fprintln(w, "Config Options:")
		for _, opt := range r.ConfigOptions {
			_, _ = fmt.Fprintf(w, "  - %s (%s) current=%v\n", opt.ID, opt.Name, opt.CurrentValue)
			for _, choice := range opt.Options {
				_, _ = fmt.Fprintf(w, "      • %-28s %s\n", choice.Value, choice.Name)
			}
		}
	}
}

func runMCP(args []string, stdout io.Writer) error {
	sock := os.Getenv("GOGO_MCP_SOCK")
	if sock == "" {
		return errors.New("GOGO_MCP_SOCK is not set; run inside an ACP session with MCP servers")
	}
	if len(args) == 0 {
		return errors.New("usage: noharness mcp <list | call <server> <method> [json_params]>")
	}

	var req bridge.MCPProxyRequest
	switch args[0] {
	case "list":
		req = bridge.MCPProxyRequest{Op: "list"}
	case "call":
		if len(args) < 3 {
			return errors.New("usage: noharness mcp call <server> <method> [json_params]")
		}
		params := map[string]any{}
		if len(args) >= 4 {
			if err := json.Unmarshal([]byte(args[3]), &params); err != nil {
				return fmt.Errorf("parse json_params: %w", err)
			}
		}
		req = bridge.MCPProxyRequest{
			Op:     "call",
			Server: args[1],
			Method: args[2],
			Params: params,
		}
	default:
		return fmt.Errorf("unknown mcp subcommand %q", args[0])
	}

	resp, err := bridge.CallMCPUnixSocket(sock, req)
	if err != nil {
		return err
	}
	if resp.Error != "" {
		return errors.New(resp.Error)
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(resp)
}

func runSkills(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("skills", flag.ContinueOnError)
	fs.SetOutput(stderr)
	homeDir := fs.String("home", defaultHomeDir(), "Home directory containing user skills/")
	cwd, _ := os.Getwd()
	workdir := fs.String("workdir", cwd, "Project working directory")
	trust := fs.Bool("trust", true, "Include repository and working-directory skills")
	asJSON := fs.Bool("json", false, "Output discovered skills as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	skills := session.DiscoverSkills(*homeDir, *workdir, *trust)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(skills)
	}
	if len(skills) == 0 {
		_, _ = fmt.Fprintln(stdout, "No skills found.")
		return nil
	}
	for _, s := range skills {
		suffix := ""
		if !s.ModelInvocation {
			suffix = " [slash-only]"
		}
		_, _ = fmt.Fprintf(stdout, "- %s: %s (%s)%s\n", s.Name, s.Description, s.Path, suffix)
	}
	return nil
}

func parseStdioMCPFlag(raw string) (schema.AnyMcpServer, error) {
	eq := strings.Index(raw, "=")
	if eq <= 0 {
		return schema.AnyMcpServer{}, fmt.Errorf("invalid --mcp_stdio %q: expected name=command [args...]", raw)
	}
	name := strings.TrimSpace(raw[:eq])
	parts := strings.Fields(raw[eq+1:])
	if name == "" || len(parts) == 0 {
		return schema.AnyMcpServer{}, fmt.Errorf("invalid --mcp_stdio %q: name and command required", raw)
	}
	return schema.AnyMcpServer{
		Stdio: &schema.McpServerStdio{
			Name:    name,
			Command: parts[0],
			Args:    parts[1:],
			Env: []schema.EnvVariable{
				{Name: "PATH", Value: os.Getenv("PATH")},
			},
		},
	}, nil
}
