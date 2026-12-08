package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// mockAntigravityAgent simulates the exact wire structure of `agy acp` for unit tests.
type mockAntigravityAgent struct {
	acp.UnimplementedAgent
	conn         *acp.AgentSideConnection
	currentModel string
	currentLevel string
}

func (a *mockAntigravityAgent) OnConnect(conn *acp.AgentSideConnection) {
	a.conn = conn
}

func (a *mockAntigravityAgent) Initialize(ctx context.Context, req schema.InitializeRequest) (*schema.InitializeResponse, error) {
	return &schema.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "Antigravity ACP Server (Mock)",
			Version: "1.5.14",
		},
		AuthMethods: []schema.AuthMethod{
			{
				ID:          "oauth-personal",
				Name:        "Log in with Google",
				Description: "Log in with your Google account",
			},
		},
	}, nil
}

func (a *mockAntigravityAgent) Login(ctx context.Context, req schema.LoginAuthRequest) (*schema.LoginAuthResponse, error) {
	return &schema.LoginAuthResponse{
		FieldMeta: map[string]any{
			"antigravity": map[string]any{
				"tier": map[string]any{"id": "g1-pro-tier", "name": "Google AI Pro"},
			},
		},
	}, nil
}

func (a *mockAntigravityAgent) NewSession(ctx context.Context, req schema.NewSessionRequest) (*schema.NewSessionResponse, error) {
	a.currentModel = "gemini-4-neon"
	a.currentLevel = "high"

	return &schema.NewSessionResponse{
		SessionID: "sess-agy-mock-1",
		Models: &schema.SessionModels{
			CurrentModelID: "gemini-4-neon-high",
			AvailableModels: []schema.ModelInfo{
				{ModelID: "gemini-4-neon-high", Name: "Gemini 4 Neon (High)"},
				{ModelID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"},
				{ModelID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)"},
				{ModelID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)"},
				{ModelID: "gemini-4-hydrogen-xhigh", Name: "Gemini 4 Hydrogen (XHigh)"},
			},
		},
		Modes: &schema.SessionModes{
			CurrentModeID: "default",
			AvailableModes: []schema.ModeInfo{
				{ID: "default", Name: "Default", Description: "Ask before edits and commands"},
				{ID: "auto", Name: "Auto", Description: "Approve edits and safe commands"},
			},
		},
		ConfigOptions: a.buildConfigOptions(),
	}, nil
}

func (a *mockAntigravityAgent) buildConfigOptions() []schema.ConfigOption {
	return []schema.ConfigOption{
		{
			ID:           "model",
			Name:         "Model",
			Category:     "model",
			Type:         "select",
			CurrentValue: a.currentModel,
			Options: []schema.SelectOption{
				{Value: "gemini-4-neon", Name: "Gemini 4 Neon"},
				{Value: "gemini-4-argon", Name: "Gemini 4 Argon"},
				{Value: "gemini-4-hydrogen", Name: "Gemini 4 Hydrogen"},
			},
		},
		{
			ID:           "thought_level",
			Name:         "Thinking Level",
			Category:     "thought_level",
			Type:         "select",
			CurrentValue: a.currentLevel,
			Options: []schema.SelectOption{
				{Value: "low", Name: "Low"},
				{Value: "medium", Name: "Medium"},
				{Value: "high", Name: "High"},
				{Value: "xhigh", Name: "Extra"},
			},
		},
	}
}

func (a *mockAntigravityAgent) SetConfigOption(ctx context.Context, req schema.SetSessionConfigOptionRequest) (*schema.SetSessionConfigOptionResponse, error) {
	switch req.ConfigID {
	case "model":
		if s, ok := req.Value.(string); ok {
			a.currentModel = s
		}
	case "thought_level":
		if s, ok := req.Value.(string); ok {
			a.currentLevel = s
		}
	}
	opts := a.buildConfigOptions()
	_ = a.conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: req.SessionID,
		Update: schema.AnySessionUpdate{
			Update: schema.ConfigOptionUpdate{
				SessionUpdate: "config_option_update",
				ConfigOptions: opts,
			},
		},
	})
	return &schema.SetSessionConfigOptionResponse{
		ConfigOptions: opts,
	}, nil
}

func (a *mockAntigravityAgent) Prompt(ctx context.Context, req schema.PromptRequest) (*schema.PromptResponse, error) {
	_ = a.conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: req.SessionID,
		Update: schema.AnySessionUpdate{
			Update: schema.AgentThoughtChunk{
				SessionUpdate: "agent_thought_chunk",
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{Type: "text", Text: "Computing 19 * 23..."},
				},
			},
		},
	})
	_ = a.conn.SessionUpdate(ctx, schema.UpdateSessionNotification{
		SessionID: req.SessionID,
		Update: schema.AnySessionUpdate{
			Update: schema.AgentMessageChunk{
				SessionUpdate: "agent_message_chunk",
				Content: schema.AnyContentBlock{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: "19 * 23 = 437 (model=" + a.currentModel + ", effort=" + a.currentLevel + ")",
					},
				},
			},
		},
	})
	thoughtTok := uint64(12)
	return &schema.PromptResponse{
		MessageID:  "msg-1",
		StopReason: schema.StopReasonEndTurn,
		Usage: &schema.Usage{
			InputTokens:   100,
			OutputTokens:  20,
			ThoughtTokens: &thoughtTok,
			TotalTokens:   120,
		},
	}, nil
}

func TestAntigravityModelAndThinkingEffortMockFlow(t *testing.T) {
	agentTr, clientTr := transport.NewMemoryTransportPair()
	t.Cleanup(func() {
		_ = agentTr.Close()
		_ = clientTr.Close()
	})

	agent := &mockAntigravityAgent{}
	var out bytes.Buffer
	client := NewAntigravityClient(&out)

	agentConn := acp.NewAgentSideConnection(agent, agentTr)
	t.Cleanup(func() { _ = agentConn.Close() })

	clientConn := acp.NewClientSideConnection(client, clientTr)
	clientConn.SetAllowLegacyProtocol(true)
	t.Cleanup(func() { _ = clientConn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	initResp, err := clientConn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info:            schema.Implementation{Name: "test-client", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	if len(initResp.AuthMethods) != 1 || initResp.AuthMethods[0].GetMethodID() != "oauth-personal" {
		t.Fatalf("Initialize() AuthMethods = %+v, want oauth-personal", initResp.AuthMethods)
	}

	if _, err := clientConn.Authenticate(ctx, schema.LoginAuthRequest{MethodID: "oauth-personal"}); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}

	sessResp, err := clientConn.NewSession(ctx, schema.NewSessionRequest{Cwd: "/workspace"})
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}

	modelOpt, ok := sessResp.ConfigOptionByID("model")
	if !ok {
		t.Fatal("NewSessionResponse missing 'model' ConfigOption")
	}
	if modelOpt.CurrentValue != "gemini-4-neon" {
		t.Errorf("initial model = %v, want gemini-4-neon", modelOpt.CurrentValue)
	}

	thoughtOpt, ok := sessResp.ConfigOptionByID("thought_level")
	if !ok {
		t.Fatal("NewSessionResponse missing 'thought_level' ConfigOption")
	}
	if thoughtOpt.CurrentValue != "high" {
		t.Errorf("initial thought_level = %v, want high", thoughtOpt.CurrentValue)
	}

	// Switch to gemini-4-hydrogen and low thinking effort
	if _, err := clientConn.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{
		SessionID: sessResp.SessionID,
		ConfigID:  "model",
		Type:      "id",
		Value:     "gemini-4-hydrogen",
	}); err != nil {
		t.Fatalf("SetConfigOption(model) error = %v", err)
	}

	setEffortResp, err := clientConn.SetConfigOption(ctx, schema.SetSessionConfigOptionRequest{
		SessionID: sessResp.SessionID,
		ConfigID:  "thought_level",
		Type:      "id",
		Value:     "low",
	})
	if err != nil {
		t.Fatalf("SetConfigOption(thought_level) error = %v", err)
	}
	if len(setEffortResp.ConfigOptions) != 2 {
		t.Fatalf("SetConfigOption ConfigOptions len = %d, want 2", len(setEffortResp.ConfigOptions))
	}

	pResp, err := clientConn.Prompt(ctx, schema.PromptRequest{
		SessionID: sessResp.SessionID,
		Prompt: []schema.AnyContentBlock{
			{Block: schema.TextContentBlock{Type: "text", Text: "What is 19 * 23?"}},
		},
	})
	if err != nil {
		t.Fatalf("Prompt() error = %v", err)
	}
	if pResp.StopReason != schema.StopReasonEndTurn {
		t.Errorf("PromptResponse.StopReason = %q, want %q", pResp.StopReason, schema.StopReasonEndTurn)
	}

	for i := 0; i < 50; i++ {
		if strings.Contains(client.ResponseText(), "437") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	gotText := client.ResponseText()
	if !strings.Contains(gotText, "437") || !strings.Contains(gotText, "gemini-4-hydrogen") {
		t.Errorf("streamed output = %q, want to contain '437' and 'gemini-4-hydrogen'", gotText)
	}
}

// TestLiveAntigravityCLI_HydrogenAndThinkingEfforts runs an end-to-end integration test
// against the real installed `agy acp` CLI, inspecting available models and thinking efforts,
// switching to `gemini-4-hydrogen`, executing a task prompt, and saving logs to disk for review.
func TestLiveAntigravityCLI_HydrogenAndThinkingEfforts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Antigravity CLI E2E test in short mode")
	}

	binPath, err := ResolveAntigravityBinary("")
	if err != nil {
		t.Skipf("Antigravity CLI not found: %v", err)
	}

	// Write logs into apps/acp-sdk/logs/antigravity for user review
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd() error = %v", err)
	}
	logDir := filepath.Join(filepath.Dir(filepath.Dir(cwd)), "logs", "antigravity")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var consoleOut bytes.Buffer
	report, err := ExecuteAntigravitySession(ctx, RunConfig{
		Binary:         binPath,
		Args:           []string{"acp"},
		Cwd:            cwd,
		Model:          "gemini-4-hydrogen",
		ThinkingEffort: "low",
		Prompt:         "Calculate 19 * 23 and reply in one short sentence containing the number 437.",
		LogDir:         logDir,
	}, &consoleOut)
	if err != nil {
		if strings.Contains(err.Error(), "Access is denied") || strings.Contains(err.Error(), "connectex") {
			t.Skipf("skipping live Antigravity CLI test inside restricted sandbox: %v", err)
		}
		t.Fatalf("ExecuteAntigravitySession() error = %v\nConsole Output:\n%s", err, consoleOut.String())
	}

	t.Logf("\n%s", consoleOut.String())

	// 1. Verify Hydrogen model is present in discovered models and config options
	if report.InitialModels == nil || len(report.InitialModels.AvailableModels) == 0 {
		t.Fatal("expected non-empty InitialModels.AvailableModels from Antigravity session/new")
	}

	foundHydrogenVariant := false
	for _, m := range report.InitialModels.AvailableModels {
		if strings.Contains(m.GetID(), "gemini-4-hydrogen") {
			foundHydrogenVariant = true
			break
		}
	}
	if !foundHydrogenVariant {
		t.Errorf("expected 'gemini-4-hydrogen-*' in InitialModels.AvailableModels, got %+v", report.InitialModels.AvailableModels)
	}

	// 2. Verify both 'model' and 'thought_level' config options were returned on session instantiation
	var hasModelOpt, hasThoughtOpt bool
	for _, opt := range report.InitialConfigOptions {
		if opt.ID == "model" {
			hasModelOpt = true
		}
		if opt.ID == "thought_level" {
			hasThoughtOpt = true
		}
	}
	if !hasModelOpt {
		t.Errorf("expected 'model' in InitialConfigOptions, got %+v", report.InitialConfigOptions)
	}
	if !hasThoughtOpt {
		t.Errorf("expected 'thought_level' in InitialConfigOptions, got %+v", report.InitialConfigOptions)
	}

	// 3. Verify active model and thinking effort switched to gemini-4-hydrogen + low
	if report.SelectedModel != "gemini-4-hydrogen" {
		t.Errorf("report.SelectedModel = %q, want %q", report.SelectedModel, "gemini-4-hydrogen")
	}
	if report.SelectedThoughtEffort != "low" {
		t.Errorf("report.SelectedThoughtEffort = %q, want %q", report.SelectedThoughtEffort, "low")
	}

	// 4. Verify task prompt response and saved log files
	if !strings.Contains(report.ResponseText, "437") {
		t.Errorf("report.ResponseText = %q, want it to contain '437'", report.ResponseText)
	}
	if report.SummaryLogPath == "" || report.WireLogPath == "" {
		t.Fatalf("expected non-empty SummaryLogPath and WireLogPath")
	}
	if _, err := os.Stat(report.SummaryLogPath); err != nil {
		t.Errorf("summary log file not found at %s: %v", report.SummaryLogPath, err)
	}
	if _, err := os.Stat(report.WireLogPath); err != nil {
		t.Errorf("wire log file not found at %s: %v", report.WireLogPath, err)
	}
}

func TestSampleWorkspaceSkillsAndContext(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd() error = %v", err)
	}
	sampleDir := filepath.Join(cwd, "sample_workspace")

	inst := FindInstructionFiles(sampleDir, true)
	if len(inst) != 1 || filepath.Base(inst[0]) != "AGENTS.md" {
		t.Fatalf("FindInstructionFiles(%q, true) = %v, want [AGENTS.md]", sampleDir, inst)
	}

	skills := DiscoverSkills(sampleDir, true)
	if len(skills) != 2 {
		t.Fatalf("DiscoverSkills(%q, true) len = %d, want 2 (got=%+v)", sampleDir, len(skills), skills)
	}

	block := BuildContextBlock(sampleDir, inst, skills)
	for _, want := range []string{"<project_instructions", "noharness-demo", "[AGENTS-OK]", "- math-check:"} {
		if !strings.Contains(block, want) {
			t.Errorf("BuildContextBlock() missing %q in:\n%s", want, block)
		}
	}
	if strings.Contains(block, "secret-slash") {
		t.Errorf("BuildContextBlock() leaked disable-model-invocation skill secret-slash")
	}

	expanded, ok := ExpandSkillCommand("/math-check 19 * 23", skills)
	if !ok || !strings.Contains(expanded, "Use the `math-check` skill: read ") || !strings.Contains(expanded, "19 * 23") {
		t.Errorf("ExpandSkillCommand(/math-check) = (%q, %v), want expanded skill prompt", expanded, ok)
	}
}

func TestLiveAntigravityCLI_SkillsAndAgents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Antigravity CLI E2E test in short mode")
	}

	binPath, err := ResolveAntigravityBinary("")
	if err != nil {
		t.Skipf("Antigravity CLI not found: %v", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd() error = %v", err)
	}
	sampleDir := filepath.Join(cwd, "sample_workspace")
	logDir := filepath.Join(filepath.Dir(filepath.Dir(cwd)), "logs", "antigravity")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var consoleOut bytes.Buffer
	report, err := ExecuteAntigravitySession(ctx, RunConfig{
		Binary:         binPath,
		Args:           []string{"acp"},
		Cwd:            sampleDir,
		Model:          "gemini-4-hydrogen",
		ThinkingEffort: "low",
		Prompt:         "/math-check Calculate 19 * 23 and state the project codename.",
		LogDir:         logDir,
		TrustProject:   true,
		InjectContext:  true,
	}, &consoleOut)
	if err != nil {
		if strings.Contains(err.Error(), "Access is denied") || strings.Contains(err.Error(), "connectex") {
			t.Skipf("skipping live Antigravity CLI test inside restricted sandbox: %v", err)
		}
		t.Fatalf("ExecuteAntigravitySession() error = %v\nConsole Output:\n%s", err, consoleOut.String())
	}

	t.Logf("\n%s", consoleOut.String())

	if len(report.LoadedInstructions) != 1 {
		t.Errorf("len(LoadedInstructions) = %d, want 1", len(report.LoadedInstructions))
	}
	if len(report.DiscoveredSkills) != 2 {
		t.Errorf("len(DiscoveredSkills) = %d, want 2", len(report.DiscoveredSkills))
	}
	if !strings.Contains(report.ResponseText, "RESULT=437 (verified via math-check skill)") {
		t.Errorf("ResponseText = %q, want substring %q", report.ResponseText, "RESULT=437 (verified via math-check skill)")
	}
	if !strings.Contains(report.ResponseText, "[AGENTS-OK]") {
		t.Errorf("ResponseText = %q, want substring %q", report.ResponseText, "[AGENTS-OK]")
	}
}
