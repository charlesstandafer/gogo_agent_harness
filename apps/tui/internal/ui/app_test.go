package ui_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/config"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui"
)

func sampleRegistry() *registry.Registry {
	return &registry.Registry{
		Version: "1.0.0",
		Agents: []registry.Agent{
			{
				ID:          "agent-alpha",
				Name:        "Alpha Coder",
				Version:     "1.0.0",
				Description: "Elite coding agent for Go and Rust",
				Authors:     []string{"Team Alpha"},
				License:     "MIT",
				Distribution: map[string]any{
					"npx": map[string]any{
						"package": "@team/alpha@1.0.0",
						"args":    []any{"--acp"},
					},
				},
			},
			{
				ID:          "agent-beta",
				Name:        "Beta Reviewer",
				Version:     "0.9.0",
				Description: "Code review agent",
				Authors:     []string{"Team Beta"},
				License:     "Apache-2.0",
				Distribution: map[string]any{
					"binary": map[string]any{
						"linux-x86_64": map[string]any{
							"cmd": "./beta-agent",
						},
					},
				},
			},
		},
	}
}

func TestApp_WindowSizeAndRender(t *testing.T) {
	app := ui.NewApp(nil)

	// Simulate window resize
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	rendered := model.View()

	if len(rendered) == 0 {
		t.Fatal("expected non-empty rendered view")
	}

	// Supply loaded registry with installation statuses
	reg := sampleRegistry()
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: reg,
		Statuses: map[string]registry.InstallStatus{
			"agent-alpha": {
				AgentID:       "agent-alpha",
				Installed:     true,
				InstalledPath: "/usr/local/bin/alpha",
				Method:        registry.InstallMethodBinary,
			},
			"agent-beta": {
				AgentID:     "agent-beta",
				Installed:   false,
				Installable: true,
				Method:      registry.InstallMethodBinary,
			},
		},
		Err: nil,
	})

	rendered = model.View()
	if !containsString(rendered, "Alpha Coder") {
		t.Errorf("expected view to contain 'Alpha Coder', got:\n%s", rendered)
	}
	if !containsString(rendered, "2 Agents (1 Installed)") {
		t.Errorf("expected header to contain '2 Agents (1 Installed)', got:\n%s", rendered)
	}
	if !containsString(rendered, "INSTALLED") {
		t.Errorf("expected inspector to display 'INSTALLED' badge, got:\n%s", rendered)
	}
}

func TestApp_InstallFlow(t *testing.T) {
	app := ui.NewApp(nil)
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})

	reg := sampleRegistry()
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: reg,
		Statuses: map[string]registry.InstallStatus{
			"agent-alpha": {
				AgentID:     "agent-alpha",
				Installed:   false,
				Installable: true,
				Method:      registry.InstallMethodBinary,
			},
		},
	})

	// Press 'i' to trigger install on selected agent-alpha
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if cmd == nil {
		t.Fatal("expected non-nil install tea.Cmd after pressing 'i'")
	}

	view := model.View()
	if !containsString(view, "INSTALLING") {
		t.Errorf("expected view to show INSTALLING state, got:\n%s", view)
	}

	// Simulate install completion message
	model, _ = model.Update(ui.AgentInstalledMsg{
		AgentID: "agent-alpha",
		Status: registry.InstallStatus{
			AgentID:       "agent-alpha",
			Installed:     true,
			InstalledPath: "/home/user/.local/bin/alpha",
			Method:        registry.InstallMethodBinary,
		},
		Err: nil,
	})

	view = model.View()
	if !containsString(view, "1 Installed") {
		t.Errorf("expected header to reflect 1 Installed after completion, got:\n%s", view)
	}
	if !containsString(view, "/home/user/.local/bin/alpha") {
		t.Errorf("expected view to show installed path '/home/user/.local/bin/alpha', got:\n%s", view)
	}
}

func TestApp_NavigationAndInspector(t *testing.T) {
	app := ui.NewApp(nil)
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: sampleRegistry(),
	})

	// Initial inspector should display Alpha Coder
	view := model.View()
	if !containsString(view, "Alpha Coder") {
		t.Fatalf("expected initial view to have Alpha Coder")
	}

	// Press 'j' to navigate down to Beta Reviewer
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	view = model.View()
	if !containsString(view, "Beta Reviewer") {
		t.Fatalf("expected view after 'j' to inspect Beta Reviewer")
	}

	// Press Tab to switch focus to Inspector
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	view = model.View()
	if !containsString(view, "scroll detail") {
		t.Errorf("expected footer to show detail scroll hints after Tab")
	}
}

func TestApp_SearchFilter(t *testing.T) {
	app := ui.NewApp(nil)
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: sampleRegistry(),
	})

	// Press '/' to activate search
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Type 'alpha'
	for _, ch := range "alpha" {
		model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
	}

	view := model.View()
	if !containsString(view, "Alpha Coder") {
		t.Errorf("expected filtered view to include Alpha Coder")
	}
	if containsString(view, "Beta Reviewer") {
		t.Errorf("expected filtered view to exclude Beta Reviewer")
	}

	// Press Esc to clear filter
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	view = model.View()
	if !containsString(view, "Beta Reviewer") {
		t.Errorf("expected view after Esc to show all agents again")
	}
}

func TestApp_FetchErrorDisplay(t *testing.T) {
	app := ui.NewApp(nil)
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})

	// Simulate fetch error from endpoint
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: nil,
		Err:      errors.New("connection refused"),
	})

	view := model.View()
	if !containsString(view, "Failed to fetch registry") {
		t.Errorf("expected error display in view, got:\n%s", view)
	}
	if !containsString(view, "connection refused") {
		t.Errorf("expected error message in view, got:\n%s", view)
	}
}

func TestApp_SmallTerminalScalingAndPagination(t *testing.T) {
	sizes := []struct {
		width  int
		height int
	}{
		{width: 80, height: 24}, // Classic standard terminal
		{width: 70, height: 20}, // Split IDE pane
		{width: 60, height: 16}, // Bottom console dock
		{width: 50, height: 14}, // Narrow compact dock
	}

	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.width, sz.height), func(t *testing.T) {
			app := ui.NewApp(nil)
			model, _ := app.Update(tea.WindowSizeMsg{Width: sz.width, Height: sz.height})
			model, _ = model.Update(ui.RegistryFetchedMsg{
				Registry: sampleRegistry(),
			})

			view := model.View()
			lines := strings.Split(view, "\n")
			if len(lines) > sz.height {
				t.Errorf("rendered view has %d lines, which exceeds terminal height %d", len(lines), sz.height)
			}

			// In compact mode, pressing Enter inspects and Tab toggles back
			model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
			detailView := model.View()
			if !containsString(detailView, "Agent Inspector") {
				t.Fatalf("expected Enter to navigate to inspector in compact mode")
			}
			detailLines := strings.Split(detailView, "\n")
			if len(detailLines) > sz.height {
				t.Errorf("rendered detail view has %d lines, which exceeds terminal height %d", len(detailLines), sz.height)
			}
		})
	}
}

func TestApp_ConfigPersistenceAndDefaults(t *testing.T) {
	t.Parallel()

	store, err := config.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("config.NewStore() error = %v", err)
	}

	app := ui.NewApp(nil, ui.WithConfigStore(store))
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	model, _ = model.Update(ui.RegistryFetchedMsg{
		Registry: sampleRegistry(),
		Statuses: map[string]registry.InstallStatus{
			"agent-alpha": {AgentID: "agent-alpha", Installed: false, Installable: true, Method: registry.InstallMethodBinary},
			"agent-beta":  {AgentID: "agent-beta", Installed: false, Installable: true, Method: registry.InstallMethodBinary},
		},
	})

	// Simulate completing an install for agent-alpha -> should persist to config.json.
	model, _ = model.Update(ui.AgentInstalledMsg{
		AgentID: "agent-alpha",
		Status: registry.InstallStatus{
			AgentID:       "agent-alpha",
			Installed:     true,
			InstalledPath: "/fake/.gogo/bin/alpha",
			Method:        registry.InstallMethodBinary,
		},
	})

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load() after install error = %v", err)
	}
	if got := loaded.ACPInstalls["agent-alpha"].Path; got != "/fake/.gogo/bin/alpha" {
		t.Errorf("ACPInstalls[agent-alpha].Path = %q, want %q", got, "/fake/.gogo/bin/alpha")
	}
	if loaded.DefaultACP != "agent-alpha" {
		t.Errorf("DefaultACP = %q, want %q", loaded.DefaultACP, "agent-alpha")
	}

	// Move down to agent-beta and press 'd' to make it the default ACP.
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})

	// Press 'm', type "gemini-4-hydrogen", press Enter to save DefaultModel.
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	for _, r := range "gemini-4-hydrogen" {
		model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	loaded, err = store.Load()
	if err != nil {
		t.Fatalf("store.Load() after defaults update error = %v", err)
	}
	if loaded.DefaultACP != "agent-beta" {
		t.Errorf("DefaultACP = %q, want %q", loaded.DefaultACP, "agent-beta")
	}
	if loaded.DefaultModel != "gemini-4-hydrogen" {
		t.Errorf("DefaultModel = %q, want %q", loaded.DefaultModel, "gemini-4-hydrogen")
	}

	// Verify header displays the active default ACP/model.
	view := model.View()
	if !containsString(view, "agent-beta / gemini-4-hydrogen") {
		t.Errorf("expected header to show 'agent-beta / gemini-4-hydrogen', got:\n%s", view)
	}
}

func containsString(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && stringContains(s, substr)
}

func stringContains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || searchSubstr(s, substr))
}

func searchSubstr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
