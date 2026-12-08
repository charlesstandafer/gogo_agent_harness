package header

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// Model represents the header component.
type Model struct {
	Width          int
	Count          int
	InstalledCount int
	DefaultACP     string
	DefaultModel   string
	IsLoaded       bool
	HasError       bool
	Compact        bool
}

// New creates a new Header model.
func New() Model {
	return Model{}
}

// SetWidth updates the viewport width.
func (m *Model) SetWidth(w int) {
	m.Width = w
}

// SetCompact sets whether the header should omit the divider to save vertical space.
func (m *Model) SetCompact(compact bool) {
	m.Compact = compact
}

// SetStatus updates the registry connectivity and item count.
func (m *Model) SetStatus(count int, isLoaded bool, hasError bool) {
	m.Count = count
	m.IsLoaded = isLoaded
	m.HasError = hasError
}

// SetInstalledCount updates the count of locally installed agents.
func (m *Model) SetInstalledCount(installed int) {
	m.InstalledCount = installed
}

// SetDefaults updates the displayed default ACP agent and model from ~/.gogo/config.json.
func (m *Model) SetDefaults(defaultACP, defaultModel string) {
	m.DefaultACP = defaultACP
	m.DefaultModel = defaultModel
}

// View renders the responsive header bar.
func (m Model) View() string {
	brand := theme.BrandBadge.Render("⚡ GOGO")
	title := theme.TitleStyle.Render("AGENT HARNESS")

	var left string
	if m.Width < 65 {
		// Compact header
		left = lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", theme.AgentNameNormal.Render("Harness"))
	} else if m.Width < 85 {
		left = lipgloss.JoinHorizontal(lipgloss.Center, brand, title)
	} else {
		subtitle := theme.SubTitleStyle.Render("• ACP Registry Explorer")
		left = lipgloss.JoinHorizontal(lipgloss.Center, brand, title, subtitle)
	}

	var right string
	if m.HasError {
		right = lipgloss.NewStyle().
			Bold(true).
			Foreground(theme.ColorTextBright).
			Background(theme.ColorError).
			Padding(0, 1).
			Render("● ERROR")
	} else if m.IsLoaded {
		var countLabel string
		if m.InstalledCount > 0 && m.Width >= 70 {
			countLabel = fmt.Sprintf("%d Agents (%d Installed)", m.Count, m.InstalledCount)
		} else {
			countLabel = fmt.Sprintf("%d Agents", m.Count)
		}
		countStr := theme.CountBadge.Render(countLabel)
		var defStr string
		if (m.DefaultACP != "" || m.DefaultModel != "") && m.Width >= 105 {
			acpName := m.DefaultACP
			if acpName == "" {
				acpName = "unset"
			}
			label := "★ " + acpName
			if m.DefaultModel != "" {
				label += " / " + m.DefaultModel
			}
			defStr = theme.SubTitleStyle.Render(label)
		}
		if m.Width < 65 {
			right = countStr
		} else if m.Width < 90 {
			badge := theme.LiveBadge.Render("● LIVE")
			right = lipgloss.JoinHorizontal(lipgloss.Center, countStr, " ", badge)
		} else if defStr != "" {
			badge := theme.LiveBadge.Render("● LIVE")
			right = lipgloss.JoinHorizontal(lipgloss.Center, defStr, "  ", countStr, "  ", badge)
		} else {
			badge := theme.LiveBadge.Render("● REGISTRY ENDPOINT")
			right = lipgloss.JoinHorizontal(lipgloss.Center, countStr, "  ", badge)
		}
	} else {
		right = theme.SubTitleStyle.Render("Fetching...")
	}

	gap := m.Width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}

	spacer := lipgloss.NewStyle().Width(gap).Render("")
	headerContent := lipgloss.JoinHorizontal(lipgloss.Center, left, spacer, right)

	if m.Compact {
		return headerContent
	}

	dividerWidth := max(10, m.Width)
	divider := lipgloss.NewStyle().
		Foreground(theme.ColorBorder).
		Render(strings.Repeat("─", dividerWidth))

	return lipgloss.JoinVertical(lipgloss.Left, headerContent, divider)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
