package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// RunConfig configures an end-to-end Antigravity ACP session and task execution.
type RunConfig struct {
	Binary         string
	Args           []string
	Cwd            string
	AuthMethod     string
	Model          string
	ThinkingEffort string
	Prompt         string
	LogDir         string
	TrustProject   bool
	InjectContext  bool
}

// RunReport captures the full session discovery, model & thinking effort catalog,
// configuration transitions, task response, usage telemetry, and wire log paths.
type RunReport struct {
	Timestamp             string                `json:"timestamp"`
	BinaryPath            string                `json:"binaryPath"`
	AgentInfo             schema.Implementation `json:"agentInfo"`
	ProtocolVersion       int                   `json:"protocolVersion"`
	AuthMethods           []schema.AuthMethod   `json:"authMethods,omitempty"`
	AuthenticatedWith     string                `json:"authenticatedWith,omitempty"`
	SessionID             string                `json:"sessionId"`
	InitialModels         *schema.SessionModels `json:"initialModels,omitempty"`
	InitialModes          *schema.SessionModes  `json:"initialModes,omitempty"`
	InitialConfigOptions  []schema.ConfigOption `json:"initialConfigOptions,omitempty"`
	ActiveConfigOptions   []schema.ConfigOption `json:"activeConfigOptions,omitempty"`
	SelectedModel         string                `json:"selectedModel,omitempty"`
	SelectedThoughtEffort string                `json:"selectedThoughtEffort,omitempty"`
	AvailableCommands     int                   `json:"availableCommandsCount"`
	LoadedInstructions    []string              `json:"loadedInstructions,omitempty"`
	DiscoveredSkills      []Skill               `json:"discoveredSkills,omitempty"`
	PromptText            string                `json:"promptText"`
	EffectivePrompt       string                `json:"effectivePrompt,omitempty"`
	ResponseText          string                `json:"responseText"`
	ThoughtText           string                `json:"thoughtText,omitempty"`
	StopReason            schema.StopReason     `json:"stopReason,omitempty"`
	Usage                 *schema.Usage         `json:"usage,omitempty"`
	SessionTitle          string                `json:"sessionTitle,omitempty"`
	UpdateCounts          map[string]int        `json:"updateCounts"`
	DurationMs            int64                 `json:"durationMs"`
	SummaryLogPath        string                `json:"summaryLogPath,omitempty"`
	WireLogPath           string                `json:"wireLogPath,omitempty"`
}

// AntigravityClient implements acp.Client to collect streaming session updates,
// thoughts, messages, and config option updates during an Antigravity ACP session.
type AntigravityClient struct {
	acp.UnimplementedClient
	out io.Writer

	mu                sync.Mutex
	responseBuilder   strings.Builder
	thoughtBuilder    strings.Builder
	configOptions     []schema.ConfigOption
	availableCommands []schema.AvailableCommand
	sessionTitle      string
	latestUsage       *schema.UsageUpdate
	updateCounts      map[string]int
}

// ResponseText returns the accumulated agent message response text thread-safely.
func (c *AntigravityClient) ResponseText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.responseBuilder.String()
}

var _ acp.Client = (*AntigravityClient)(nil)

// NewAntigravityClient creates a new AntigravityClient writing human-readable progress to out.
func NewAntigravityClient(out io.Writer) *AntigravityClient {
	if out == nil {
		out = io.Discard
	}
	return &AntigravityClient{
		out:          out,
		updateCounts: make(map[string]int),
	}
}

// RequestPermission automatically approves safe read/workspace requests during non-interactive runs.
func (c *AntigravityClient) RequestPermission(ctx context.Context, req schema.RequestPermissionRequest) (*schema.RequestPermissionResponse, error) {
	if len(req.Options) > 0 {
		optID := req.Options[0].OptionID
		for _, opt := range req.Options {
			if strings.Contains(strings.ToLower(string(opt.Kind)), "allow") || strings.Contains(strings.ToLower(opt.OptionID), "allow") {
				optID = opt.OptionID
				break
			}
		}
		toolCallID := ""
		if req.ToolCall != nil {
			toolCallID = req.ToolCall.ToolCallID
		}
		fmt.Fprintf(c.out, "  [Permission] Auto-selecting option %q for tool call %s\n", optID, toolCallID)
		return &schema.RequestPermissionResponse{
			Outcome: schema.AnyPermissionOutcome{
				Outcome: schema.AllowedOutcome{
					Outcome:  "selected",
					OptionID: optID,
				},
			},
		}, nil
	}
	return &schema.RequestPermissionResponse{
		Outcome: schema.AnyPermissionOutcome{
			Outcome: schema.DeniedOutcome{
				Outcome: "cancelled",
			},
		},
	}, nil
}

// SessionUpdate processes real-time notifications from the Antigravity ACP server.
func (c *AntigravityClient) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	if notif.Update.Update == nil {
		return nil
	}

	kind := notif.Update.Update.SessionUpdateKind()

	c.mu.Lock()
	c.updateCounts[kind]++
	c.mu.Unlock()

	switch u := notif.Update.Update.(type) {
	case schema.AgentMessageChunk:
		text := extractText(u.Content.Block)
		c.mu.Lock()
		c.responseBuilder.WriteString(text)
		c.mu.Unlock()
		fmt.Fprint(c.out, text)

	case schema.AgentMessageUpdate:
		for _, b := range u.Content {
			text := extractText(b.Block)
			c.mu.Lock()
			c.responseBuilder.WriteString(text)
			c.mu.Unlock()
			fmt.Fprint(c.out, text)
		}

	case schema.AgentThoughtChunk:
		text := extractText(u.Content.Block)
		c.mu.Lock()
		c.thoughtBuilder.WriteString(text)
		c.mu.Unlock()

	case schema.AgentThoughtUpdate:
		for _, b := range u.Content {
			text := extractText(b.Block)
			c.mu.Lock()
			c.thoughtBuilder.WriteString(text)
			c.mu.Unlock()
		}

	case schema.ConfigOptionUpdate:
		c.mu.Lock()
		c.configOptions = u.ConfigOptions
		c.mu.Unlock()

	case schema.AvailableCommandsUpdate:
		c.mu.Lock()
		c.availableCommands = u.AvailableCommands
		c.mu.Unlock()

	case schema.SessionInfoUpdate:
		if u.Title != nil {
			c.mu.Lock()
			c.sessionTitle = *u.Title
			c.mu.Unlock()
		}

	case schema.UsageUpdate:
		uCopy := u
		c.mu.Lock()
		c.latestUsage = &uCopy
		c.mu.Unlock()
	}

	return nil
}

func extractText(block schema.ContentBlock) string {
	switch b := block.(type) {
	case schema.TextContentBlock:
		return b.Text
	case *schema.TextContentBlock:
		return b.Text
	default:
		return ""
	}
}

// ResolveAntigravityBinary finds the installed `agy` CLI executable on the host.
func ResolveAntigravityBinary(override string) (string, error) {
	if override != "" {
		if path, err := exec.LookPath(override); err == nil {
			return path, nil
		}
		if _, err := os.Stat(override); err == nil {
			return override, nil
		}
		return "", fmt.Errorf("specified antigravity binary %q not found", override)
	}

	if envBin := os.Getenv("AGY_BINARY"); envBin != "" {
		if _, err := os.Stat(envBin); err == nil {
			return envBin, nil
		}
	}

	if path, err := exec.LookPath("agy"); err == nil {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err == nil {
		candidates := []string{
			filepath.Join(home, ".gemini", "bin", "agy.exe"),
			filepath.Join(home, ".gemini", "bin", "agy"),
			filepath.Join(home, ".local", "bin", "agy.exe"),
			filepath.Join(home, ".local", "bin", "agy"),
		}
		for _, c := range candidates {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c, nil
			}
		}
	}

	return "", errors.New("antigravity CLI (agy) not found on PATH or in ~/.gemini/bin")
}

// ExecuteAntigravitySession runs the full ACP lifecycle against Antigravity:
//  1. Spawns `agy acp` over stdio NDJSON transport
//  2. Performs `initialize` and `authenticate`
//  3. Creates a session (`session/new`) and inspects models, thinking efforts (`thought_level`), and modes
//  4. Configures the requested model (e.g. `gemini-4-hydrogen`) and thinking effort (e.g. `low`, `medium`, `high`, `xhigh`)
//  5. Sends the task prompt (`session/prompt`), streams the response, and writes structured logs if LogDir is set
func ExecuteAntigravitySession(ctx context.Context, cfg RunConfig, out io.Writer) (*RunReport, error) {
	if out == nil {
		out = os.Stdout
	}
	start := time.Now()

	binPath, err := ResolveAntigravityBinary(cfg.Binary)
	if err != nil {
		return nil, err
	}

	args := cfg.Args
	if len(args) == 0 {
		args = []string{"acp"}
	}

	cwd := cfg.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	var wireMu sync.Mutex
	var wireEvents []map[string]any
	observer := func(ev connection.StreamEvent) {
		wireMu.Lock()
		defer wireMu.Unlock()
		wireEvents = append(wireEvents, map[string]any{
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"direction": string(ev.Direction),
			"message":   ev.Message,
		})
	}

	fmt.Fprintf(out, "=== 1. Spawning Antigravity ACP Server ===\n")
	fmt.Fprintf(out, "Binary: %s %s\n\n", binPath, strings.Join(args, " "))

	proc, err := transport.SpawnProcess(ctx, binPath, args)
	if err != nil {
		return nil, fmt.Errorf("spawn antigravity process: %w", err)
	}
	defer func() { _ = proc.Close() }()

	client := NewAntigravityClient(out)
	conn := acp.ConnectToAgentWithTransport(client, proc, acp.WithConnectionObserver(observer))
	conn.SetAllowLegacyProtocol(true)
	defer func() { _ = conn.Close() }()

	// 1. Initialize
	initResp, err := conn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "gogo-antigravity-example",
			Title:   "GoGo Antigravity ACP Example Client",
			Version: acp.Version,
		},
		Capabilities: &schema.ClientCapabilities{},
	})
	if err != nil {
		return nil, fmt.Errorf("initialize failed: %w", err)
	}

	effInfo := initResp.EffectiveInfo()
	fmt.Fprintf(out, "=== 2. Handshake & Capabilities ===\n")
	fmt.Fprintf(out, "Connected to: %s (v%s) [protocolVersion=%d]\n", effInfo.Name, effInfo.Version, initResp.ProtocolVersion)
	if len(initResp.AuthMethods) > 0 {
		fmt.Fprintf(out, "Advertised Auth Methods:\n")
		for _, am := range initResp.AuthMethods {
			fmt.Fprintf(out, "  • %-18s %s (%s)\n", am.GetMethodID(), am.Name, am.Description)
		}
	}
	fmt.Fprintln(out)

	// 2. Authenticate if auth methods are advertised
	authMethod := cfg.AuthMethod
	if authMethod == "" && len(initResp.AuthMethods) > 0 {
		authMethod = initResp.AuthMethods[0].GetMethodID()
	}
	if authMethod != "" {
		if _, err := conn.Authenticate(ctx, schema.LoginAuthRequest{MethodID: authMethod}); err != nil {
			return nil, fmt.Errorf("authenticate(%q) failed: %w", authMethod, err)
		}
		fmt.Fprintf(out, "Authenticated via method: %s\n\n", authMethod)
	}

	// 3. Create session (session/new)
	sessResp, err := conn.NewSession(ctx, schema.NewSessionRequest{
		Cwd:        cwd,
		McpServers: []schema.AnyMcpServer{},
	})
	if err != nil {
		return nil, fmt.Errorf("session/new failed: %w", err)
	}

	fmt.Fprintf(out, "=== 3. Session Instantiation & Model / Thinking Effort Discovery ===\n")
	fmt.Fprintf(out, "Session ID: %s\n\n", sessResp.SessionID)

	printSessionDiscovery(out, sessResp)

	activeOpts := sessResp.ConfigOptions
	selectedModel := ""
	selectedEffort := ""

	if modelOpt, ok := sessResp.ConfigOptionByID("model"); ok {
		selectedModel = fmt.Sprintf("%v", modelOpt.CurrentValue)
	}
	if effortOpt, ok := sessResp.ConfigOptionByID("thought_level"); ok {
		selectedEffort = fmt.Sprintf("%v", effortOpt.CurrentValue)
	}

	// 4. Configure Model if requested
	if cfg.Model != "" {
		fmt.Fprintf(out, "=== 4. Configuring Session Model & Thinking Effort ===\n")
		fmt.Fprintf(out, "Setting model -> %q\n", cfg.Model)
		setResp, err := conn.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{
			SessionID: sessResp.SessionID,
			ConfigID:  "model",
			Type:      "id",
			Value:     cfg.Model,
		})
		if err != nil {
			return nil, fmt.Errorf("set model %q failed: %w", cfg.Model, err)
		}
		if setResp != nil && len(setResp.ConfigOptions) > 0 {
			activeOpts = setResp.ConfigOptions
		}
		selectedModel = cfg.Model
	}

	// 5. Configure Thinking Effort (thought_level) if requested
	if cfg.ThinkingEffort != "" {
		if cfg.Model == "" {
			fmt.Fprintf(out, "=== 4. Configuring Session Model & Thinking Effort ===\n")
		}
		fmt.Fprintf(out, "Setting thought_level -> %q\n", cfg.ThinkingEffort)
		setResp, err := conn.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{
			SessionID: sessResp.SessionID,
			ConfigID:  "thought_level",
			Type:      "id",
			Value:     cfg.ThinkingEffort,
		})
		if err != nil {
			return nil, fmt.Errorf("set thought_level %q failed: %w", cfg.ThinkingEffort, err)
		}
		if setResp != nil && len(setResp.ConfigOptions) > 0 {
			activeOpts = setResp.ConfigOptions
		}
		selectedEffort = cfg.ThinkingEffort
	}

	if cfg.Model != "" || cfg.ThinkingEffort != "" {
		for _, opt := range activeOpts {
			if opt.ID == "model" {
				selectedModel = fmt.Sprintf("%v", opt.CurrentValue)
			}
			if opt.ID == "thought_level" {
				selectedEffort = fmt.Sprintf("%v", opt.CurrentValue)
			}
		}
		fmt.Fprintf(out, "Active Session Config: model=%q, thought_level=%q\n\n", selectedModel, selectedEffort)
	}

	// 6. Send Task Prompt and await response
	var (
		promptResp         *schema.PromptResponse
		loadedInstructions []string
		discoveredSkills   []Skill
		effectivePrompt    string
	)
	if cfg.Prompt != "" {
		effectivePrompt = cfg.Prompt
		if cfg.InjectContext {
			loadedInstructions = FindInstructionFiles(cwd, cfg.TrustProject)
			discoveredSkills = DiscoverSkills(cwd, cfg.TrustProject)
			if expanded, ok := ExpandSkillCommand(cfg.Prompt, discoveredSkills); ok {
				effectivePrompt = expanded
			}
			ctxBlock := BuildContextBlock(cwd, loadedInstructions, discoveredSkills)
			effectivePrompt = ctxBlock + effectivePrompt

			fmt.Fprintf(out, "=== 4b. NoHarness Context & Skills Discovery ===\n")
			fmt.Fprintf(out, "Workdir: %s (trust=%v)\n", cwd, cfg.TrustProject)
			fmt.Fprintf(out, "Instructions: %v\n", loadedInstructions)
			for _, s := range discoveredSkills {
				fmt.Fprintf(out, "  • skill %-16s modelInvocation=%v (%s)\n", s.Name, s.ModelInvocation, s.Path)
			}
			fmt.Fprintln(out)
		}

		fmt.Fprintf(out, "=== 5. Task Prompt & Streaming Response ===\n")
		fmt.Fprintf(out, "Prompt: %s\n", cfg.Prompt)
		fmt.Fprintf(out, "Response: ")

		promptResp, err = conn.Prompt(ctx, schema.PromptRequest{
			SessionID: sessResp.SessionID,
			Prompt: []schema.AnyContentBlock{
				{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: effectivePrompt,
					},
				},
			},
		})
		if err != nil {
			return nil, fmt.Errorf("session/prompt failed: %w", err)
		}
		fmt.Fprintln(out)
		if promptResp.StopReason != "" {
			fmt.Fprintf(out, "Stop Reason: %s\n", promptResp.StopReason)
		}
		if promptResp.Usage != nil {
			thoughtTok := uint64(0)
			if promptResp.Usage.ThoughtTokens != nil {
				thoughtTok = *promptResp.Usage.ThoughtTokens
			}
			fmt.Fprintf(out, "Token Usage: input=%d, output=%d, thought=%d, total=%d\n",
				promptResp.Usage.InputTokens,
				promptResp.Usage.OutputTokens,
				thoughtTok,
				promptResp.Usage.TotalTokens,
			)
		}
		fmt.Fprintln(out)
	}

	// Close session cleanly
	_, _ = conn.CloseSession(ctx, schema.CloseSessionRequest{SessionID: sessResp.SessionID})

	client.mu.Lock()
	respText := client.responseBuilder.String()
	thoughtText := client.thoughtBuilder.String()
	cmdCount := len(client.availableCommands)
	sessTitle := client.sessionTitle
	updateCounts := make(map[string]int, len(client.updateCounts))
	for k, v := range client.updateCounts {
		updateCounts[k] = v
	}
	client.mu.Unlock()

	report := &RunReport{
		Timestamp:             time.Now().UTC().Format(time.RFC3339),
		BinaryPath:            binPath,
		AgentInfo:             effInfo,
		ProtocolVersion:       initResp.ProtocolVersion,
		AuthMethods:           initResp.AuthMethods,
		AuthenticatedWith:     authMethod,
		SessionID:             sessResp.SessionID,
		InitialModels:         sessResp.Models,
		InitialModes:          sessResp.Modes,
		InitialConfigOptions:  sessResp.ConfigOptions,
		ActiveConfigOptions:   activeOpts,
		SelectedModel:         selectedModel,
		SelectedThoughtEffort: selectedEffort,
		AvailableCommands:     cmdCount,
		LoadedInstructions:    loadedInstructions,
		DiscoveredSkills:      discoveredSkills,
		PromptText:            cfg.Prompt,
		EffectivePrompt:       effectivePrompt,
		ResponseText:          respText,
		ThoughtText:           thoughtText,
		SessionTitle:          sessTitle,
		UpdateCounts:          updateCounts,
		DurationMs:            time.Since(start).Milliseconds(),
	}
	if promptResp != nil {
		report.StopReason = promptResp.StopReason
		report.Usage = promptResp.Usage
	}

	if cfg.LogDir != "" {
		summaryPath, wirePath, logErr := writeRunLogs(cfg.LogDir, report, func() []map[string]any {
			wireMu.Lock()
			defer wireMu.Unlock()
			copied := make([]map[string]any, len(wireEvents))
			copy(copied, wireEvents)
			return copied
		}())
		if logErr != nil {
			return report, fmt.Errorf("write run logs: %w", logErr)
		}
		report.SummaryLogPath = summaryPath
		report.WireLogPath = wirePath
		fmt.Fprintf(out, "=== 6. Saved Integration Run Logs ===\n")
		fmt.Fprintf(out, "Summary Report: %s\n", summaryPath)
		fmt.Fprintf(out, "Wire NDJSON:    %s\n", wirePath)
	}

	return report, nil
}

func printSessionDiscovery(out io.Writer, sess *schema.NewSessionResponse) {
	for _, opt := range sess.ConfigOptions {
		fmt.Fprintf(out, "Config Option [%s] (%s, type=%s, currentValue=%v):\n", opt.ID, opt.Name, opt.Type, opt.CurrentValue)
		for _, choice := range opt.Options {
			marker := " "
			if fmt.Sprintf("%v", opt.CurrentValue) == choice.Value {
				marker = "*"
			}
			if choice.Description != "" {
				fmt.Fprintf(out, "  %s %-32s %-28s (%s)\n", marker, choice.Value, choice.Name, choice.Description)
			} else {
				fmt.Fprintf(out, "  %s %-32s %s\n", marker, choice.Value, choice.Name)
			}
		}
		fmt.Fprintln(out)
	}

	if sess.Models != nil && len(sess.Models.AvailableModels) > 0 {
		fmt.Fprintf(out, "Combined Model+Effort Catalog (models.currentModelId=%q, %d variants):\n",
			sess.Models.CurrentModelID, len(sess.Models.AvailableModels))
		for _, m := range sess.Models.AvailableModels {
			marker := " "
			if m.GetID() == sess.Models.CurrentModelID {
				marker = "*"
			}
			fmt.Fprintf(out, "  %s %-34s %s\n", marker, m.GetID(), m.Name)
		}
		fmt.Fprintln(out)
	}
}

func writeRunLogs(logDir string, report *RunReport, wireEvents []map[string]any) (string, string, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", "", err
	}

	ts := time.Now().UTC().Format("20060102-150405")
	modelSlug := strings.ReplaceAll(report.SelectedModel, "/", "_")
	if modelSlug == "" {
		modelSlug = "default"
	}
	effortSlug := report.SelectedThoughtEffort
	if effortSlug == "" {
		effortSlug = "default"
	}

	baseName := fmt.Sprintf("antigravity_acp_%s_%s_%s", modelSlug, effortSlug, ts)
	summaryPath := filepath.Join(logDir, baseName+"_report.json")
	wirePath := filepath.Join(logDir, baseName+"_wire.jsonl")

	report.SummaryLogPath = summaryPath
	report.WireLogPath = wirePath

	reportBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(summaryPath, reportBytes, 0o644); err != nil {
		return "", "", err
	}

	// Also write a "latest_report.json" and "latest_wire.jsonl" for quick inspection
	_ = os.WriteFile(filepath.Join(logDir, "antigravity_latest_report.json"), reportBytes, 0o644)

	var wireBuf strings.Builder
	for _, ev := range wireEvents {
		line, err := json.Marshal(ev)
		if err != nil {
			continue
		}
		wireBuf.Write(line)
		wireBuf.WriteByte('\n')
	}
	wireData := []byte(wireBuf.String())
	if err := os.WriteFile(wirePath, wireData, 0o644); err != nil {
		return summaryPath, "", err
	}
	_ = os.WriteFile(filepath.Join(logDir, "antigravity_latest_wire.jsonl"), wireData, 0o644)

	return summaryPath, wirePath, nil
}

func main() {
	binFlag := flag.String("binary", "", "Path to Antigravity CLI binary (auto-detected if empty)")
	cwdFlag := flag.String("cwd", "", "Working directory for the ACP session (defaults to current directory)")
	trustFlag := flag.Bool("trust", false, "Trust project AGENTS.md and .agents/skills/ in cwd")
	injectContextFlag := flag.Bool("inject-context", false, "Prepend FreeHand-style <context> block and expand /skill-name commands")
	modelFlag := flag.String("model", "gemini-4-hydrogen", "Model config option ID to select (e.g. gemini-4-hydrogen, gemini-4-neon, gemini-4-argon)")
	effortFlag := flag.String("effort", "low", "Thinking effort level (low, medium, high, xhigh)")
	promptFlag := flag.String("prompt", "Confirm which model family you are running on and solve: what is 19 * 23? Reply concisely in one sentence.", "Task prompt to send to the session")
	logDirFlag := flag.String("log-dir", "logs/antigravity", "Directory to save structured run report and NDJSON wire logs")
	timeoutFlag := flag.Duration("timeout", 90*time.Second, "Timeout for the ACP session and task execution")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, *timeoutFlag)
	defer cancel()

	cfg := RunConfig{
		Binary:         *binFlag,
		Cwd:            *cwdFlag,
		Model:          *modelFlag,
		ThinkingEffort: *effortFlag,
		Prompt:         *promptFlag,
		LogDir:         *logDirFlag,
		TrustProject:   *trustFlag,
		InjectContext:  *injectContextFlag || *trustFlag,
	}

	if _, err := ExecuteAntigravitySession(ctx, cfg, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "Error running Antigravity ACP example: %v\n", err)
		os.Exit(1)
	}
}
