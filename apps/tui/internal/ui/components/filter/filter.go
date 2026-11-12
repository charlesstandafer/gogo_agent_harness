package filter

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// Model wraps textinput for search/filtering.
type Model struct {
	Input  textinput.Model
	Active bool
	Width  int
}

// New creates a new search filter model.
func New() Model {
	ti := textinput.New()
	ti.Placeholder = "Filter agents by name, ID, author, or description... (press Esc to cancel)"
	ti.Prompt = "🔍 "
	ti.PromptStyle = theme.SearchPrompt
	ti.TextStyle = lipgloss.NewStyle().Foreground(theme.ColorTextBright)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.ColorTextMuted)
	ti.CharLimit = 64

	return Model{
		Input:  ti,
		Active: false,
	}
}

// SetWidth updates the filter bar width.
func (m *Model) SetWidth(w int) {
	m.Width = w
	m.Input.Width = w - 6
}

// Value returns the current filter text.
func (m Model) Value() string {
	return m.Input.Value()
}

// Focus activates the search input.
func (m *Model) Focus() tea.Cmd {
	m.Active = true
	return m.Input.Focus()
}

// Blur deactivates the search input.
func (m *Model) Blur() {
	m.Active = false
	m.Input.Blur()
}

// Reset clears the filter.
func (m *Model) Reset() {
	m.Input.Reset()
	m.Blur()
}

// Update processes Bubble Tea messages.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.Active {
		return m, nil
	}
	var cmd tea.Cmd
	m.Input, cmd = m.Input.Update(msg)
	return m, cmd
}

// View renders the search filter bar.
func (m Model) View() string {
	if !m.Active && m.Value() == "" {
		return ""
	}

	boxStyle := theme.SearchBox.Width(m.Width - 2)
	return boxStyle.Render(m.Input.View())
}
