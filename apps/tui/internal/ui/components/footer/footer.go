package footer

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// Model represents the footer keybinding bar.
type Model struct {
	Width         int
	IsSearching   bool
	IsDetail      bool
	IsCompact     bool
	StatusMessage string
	IsError       bool
}

// New creates a new footer model.
func New() Model {
	return Model{}
}

// SetWidth updates width.
func (m *Model) SetWidth(w int) {
	m.Width = w
}

// SetState updates search and panel focus states.
func (m *Model) SetState(isSearching bool, isDetail bool, isCompact bool) {
	m.IsSearching = isSearching
	m.IsDetail = isDetail
	m.IsCompact = isCompact
}

// SetNotification displays a status or installation notification on the right side of the footer.
func (m *Model) SetNotification(msg string, isError bool) {
	m.StatusMessage = msg
	m.IsError = isError
}

// View renders the bottom status/shortcuts bar.
func (m Model) View() string {
	renderKey := func(key, desc string) string {
		k := theme.HelpKey.Render(key)
		d := theme.HelpDesc.Render(desc)
		return k + " " + d
	}

	var items []string
	switch {
	case m.IsSearching:
		items = []string{
			renderKey("[Enter]", "apply"),
			renderKey("[Esc]", "cancel / clear"),
		}

	case m.IsDetail:
		if m.Width < 75 {
			items = []string{
				renderKey("↑/↓", "scroll detail"),
				renderKey("[i]", "install"),
				renderKey("[Tab/Esc]", "back"),
				renderKey("[q]", "quit"),
			}
		} else {
			items = []string{
				renderKey("↑/↓ / PgUp/Dn", "scroll detail"),
				renderKey("[i]", "install"),
				renderKey("[Tab] / [Esc]", "back to list"),
				renderKey("[/]", "search"),
				renderKey("[r]", "reload"),
				renderKey("[q]", "quit"),
			}
		}

	default:
		if m.Width < 70 {
			items = []string{
				renderKey("↑/↓", "nav"),
				renderKey("[p/n]", "page"),
				renderKey("[i]", "install"),
				renderKey("[Enter]", "inspect"),
				renderKey("[/]", "find"),
				renderKey("[q]", "quit"),
			}
		} else if m.Width < 90 {
			items = []string{
				renderKey("↑/↓ / j/k", "nav"),
				renderKey("[p]/[n]", "page"),
				renderKey("[i]", "install"),
				renderKey("[Enter/Tab]", "inspect"),
				renderKey("[/]", "search"),
				renderKey("[q]", "quit"),
			}
		} else {
			items = []string{
				renderKey("↑/↓ / j/k", "navigate"),
				renderKey("[p]/[n]", "page"),
				renderKey("[i]", "install"),
				renderKey("[Tab]", "toggle pane"),
				renderKey("[Enter]", "inspect"),
				renderKey("[/]", "search"),
				renderKey("[r]", "reload"),
				renderKey("[q]", "quit"),
			}
		}
	}

	left := strings.Join(items, "  •  ")

	var right string
	if m.StatusMessage != "" {
		style := lipgloss.NewStyle().Bold(true).Foreground(theme.ColorSuccess)
		if m.IsError {
			style = lipgloss.NewStyle().Bold(true).Foreground(theme.ColorError)
		}
		right = style.Render(m.StatusMessage)
	} else if m.Width >= 85 {
		right = theme.SubTitleStyle.Render("Gogo Agent Harness • ACP v2")
	}

	if right == "" {
		return left
	}

	gap := m.Width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		if m.StatusMessage != "" {
			return right
		}
		return left
	}

	spacer := lipgloss.NewStyle().Width(gap).Render("")
	return lipgloss.JoinHorizontal(lipgloss.Center, left, spacer, right)
}
