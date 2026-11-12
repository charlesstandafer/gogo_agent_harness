package list_test

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/list"
)

func makeTestAgents(count int) []registry.Agent {
	var agents []registry.Agent
	for i := 1; i <= count; i++ {
		agents = append(agents, registry.Agent{
			ID:          fmt.Sprintf("agent-%02d", i),
			Name:        fmt.Sprintf("Agent %02d Name", i),
			Version:     "1.2.0",
			Description: fmt.Sprintf("Description for agent %02d", i),
			Authors:     []string{fmt.Sprintf("Author %02d", i)},
			License:     "MIT",
			Distribution: map[string]any{
				"npx": map[string]any{
					"package": fmt.Sprintf("@org/agent-%02d", i),
				},
			},
		})
	}
	return agents
}

func TestList_PaginationCalculations(t *testing.T) {
	l := list.New()
	agents := makeTestAgents(25)
	l.SetAgents(agents)

	// Panel height = 20: paginationHeight = 2 (divider + bar), chrome = 5, pageSize = 15
	l.SetSize(80, 20)

	if l.PageSize() != 15 {
		t.Fatalf("expected PageSize=15 for height 20, got %d", l.PageSize())
	}
	if l.TotalPages() != 2 {
		t.Fatalf("expected TotalPages=2 for 25 items at 15/page, got %d", l.TotalPages())
	}
	if l.CurrentPage() != 0 {
		t.Fatalf("expected initial CurrentPage=0, got %d", l.CurrentPage())
	}

	// Panel height = 12 (compact): paginationHeight = 1 (1-line bar), chrome = 4, pageSize = 8
	l.SetSize(80, 12)
	if l.PageSize() != 8 {
		t.Fatalf("expected PageSize=8 for height 12, got %d", l.PageSize())
	}
	if l.TotalPages() != 4 {
		t.Fatalf("expected TotalPages=4 for 25 items at 8/page, got %d", l.TotalPages())
	}
}

func TestList_NavigationAndPageTurning(t *testing.T) {
	l := list.New()
	agents := makeTestAgents(25)
	l.SetAgents(agents)
	l.SetSize(80, 14) // PageSize = 14 - 5 = 9

	ps := l.PageSize()
	if ps != 9 {
		t.Fatalf("expected PageSize=9, got %d", ps)
	}

	// Move down with 'j' to item 8 (last item of page 0)
	for i := 0; i < 8; i++ {
		l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	}
	if l.Cursor() != 8 {
		t.Fatalf("expected cursor=8, got %d", l.Cursor())
	}
	if l.CurrentPage() != 0 {
		t.Fatalf("expected page=0, got %d", l.CurrentPage())
	}

	// One more 'j' turns to page 1
	l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if l.Cursor() != 9 {
		t.Fatalf("expected cursor=9, got %d", l.Cursor())
	}
	if l.CurrentPage() != 1 {
		t.Fatalf("expected page=1 after turning page with 'j', got %d", l.CurrentPage())
	}

	// Jump forward with 'n' (next page)
	l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if l.CurrentPage() != 2 {
		t.Fatalf("expected page=2 after 'n', got %d", l.CurrentPage())
	}

	// Jump backward with 'p' (previous page)
	l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if l.CurrentPage() != 1 {
		t.Fatalf("expected page=1 after 'p', got %d", l.CurrentPage())
	}

	// Jump to end with 'G'
	l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if l.Cursor() != 24 {
		t.Fatalf("expected cursor=24 after 'G', got %d", l.Cursor())
	}
	if l.CurrentPage() != 2 {
		t.Fatalf("expected page=2 on last item, got %d", l.CurrentPage())
	}

	// Jump to start with 'g'
	l, _ = l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if l.Cursor() != 0 {
		t.Fatalf("expected cursor=0 after 'g', got %d", l.Cursor())
	}
	if l.CurrentPage() != 0 {
		t.Fatalf("expected page=0 after 'g', got %d", l.CurrentPage())
	}
}

func TestList_HeightConstraintSmallTerminals(t *testing.T) {
	l := list.New()
	agents := makeTestAgents(30)
	l.SetAgents(agents)

	// Test a range of small and standard terminal dimensions
	sizes := []struct {
		width  int
		height int
	}{
		{width: 80, height: 24}, // Standard terminal
		{width: 80, height: 20}, // Standard split
		{width: 60, height: 15}, // Small IDE bottom dock
		{width: 50, height: 12}, // Compact split
		{width: 40, height: 10}, // Narrow split
		{width: 30, height: 8},  // Ultra-compact
	}

	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.width, sz.height), func(t *testing.T) {
			l.SetSize(sz.width, sz.height)
			view := l.View()

			renderedHeight := lipgloss.Height(view)
			if renderedHeight > sz.height {
				t.Errorf("rendered height %d exceeds allocated height %d", renderedHeight, sz.height)
			}

			// Check that view contains pagination bar
			if !strings.Contains(view, "[p]") || !strings.Contains(view, "[n]") {
				t.Errorf("expected view to contain pagination indicators [p] and [n]")
			}
		})
	}
}

func TestList_ColumnScalingLevels(t *testing.T) {
	l := list.New()
	agents := []registry.Agent{
		{
			ID:          "agent-gogo-coder",
			Name:        "Gogo Agent Coder",
			Version:     "2.1.0",
			Description: "Advanced autonomous coding assistant",
			Authors:     []string{"Gogo Team", "Deepmind"},
			License:     "Apache-2.0",
			Distribution: map[string]any{
				"binary": map[string]any{
					"linux-x86_64": map[string]any{"cmd": "./gogo"},
				},
			},
		},
	}
	l.SetAgents(agents)

	tests := []struct {
		name       string
		width      int
		shouldHave []string
		shouldOmit []string
	}{
		{
			name:       "Ultra-compact (< 38 cols)",
			width:      30,
			shouldHave: []string{"Gogo", "bin"},
			shouldOmit: []string{"v2.1.0", "agent-gogo-coder", "Gogo Team"},
		},
		{
			name:       "Compact (38-55 cols)",
			width:      48,
			shouldHave: []string{"Gogo", "v2.1.0", "bin"},
			shouldOmit: []string{"agent-gogo-coder", "Gogo Team"},
		},
		{
			name:       "Medium (56-75 cols)",
			width:      68,
			shouldHave: []string{"Gogo", "v2.1.0", "agent-gogo", "bin"},
			shouldOmit: []string{"Gogo Team"},
		},
		{
			name:       "Wide (>= 76 cols)",
			width:      95,
			shouldHave: []string{"Gogo", "v2.1.0", "agent-gogo", "Gogo Team", "bin"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l.SetSize(tc.width, 15)
			view := l.View()

			for _, req := range tc.shouldHave {
				if !strings.Contains(view, req) {
					t.Errorf("expected view to contain %q at width %d, view:\n%s", req, tc.width, view)
				}
			}

			for _, omit := range tc.shouldOmit {
				if strings.Contains(view, omit) {
					t.Errorf("expected view to omit %q at width %d for clean fit", omit, tc.width)
				}
			}
		})
	}
}
