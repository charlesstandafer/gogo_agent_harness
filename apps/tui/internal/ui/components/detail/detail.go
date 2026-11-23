package detail

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// Model represents the detail/inspector panel.
type Model struct {
	agent        *registry.Agent
	status       registry.InstallStatus
	hasStatus    bool
	installing   bool
	installError string
	viewport     viewport.Model
	width        int
	height       int
	isFocused    bool
	isCompact    bool
}

// New creates a new detail inspector model.
func New() Model {
	vp := viewport.New(0, 0)
	return Model{
		viewport: vp,
	}
}

// SetAgent updates the currently inspected agent.
func (m *Model) SetAgent(a *registry.Agent) {
	if m.agent == nil || a == nil || m.agent.ID != a.ID {
		m.installError = ""
	}
	m.agent = a
	m.updateContent()
}

// SetAgentWithStatus updates the currently inspected agent along with its installation state.
func (m *Model) SetAgentWithStatus(a *registry.Agent, st registry.InstallStatus, hasStatus bool, installing bool) {
	if m.agent == nil || a == nil || m.agent.ID != a.ID {
		m.installError = ""
	}
	m.agent = a
	m.status = st
	m.hasStatus = hasStatus
	m.installing = installing
	m.updateContent()
}

// SetInstallError records or clears an installation error message for the inspected agent.
func (m *Model) SetInstallError(errStr string) {
	m.installError = errStr
	m.updateContent()
}

// SetSize updates dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
	contentWidth := max(16, w-4)
	contentHeight := max(1, h-3)
	m.viewport.Width = contentWidth
	m.viewport.Height = contentHeight
	m.updateContent()
}

// SetFocused sets whether this panel has active input focus.
func (m *Model) SetFocused(focused bool) {
	m.isFocused = focused
}

// SetCompact sets whether the TUI is running in compact mode.
func (m *Model) SetCompact(compact bool) {
	m.isCompact = compact
	m.updateContent()
}

func (m *Model) updateContent() {
	if m.agent == nil {
		emptyMsg := lipgloss.NewStyle().
			Foreground(theme.ColorTextMuted).
			Padding(4, 2).
			Render("Select an agent from the registry list to inspect details.")
		m.viewport.SetContent(emptyMsg)
		return
	}

	a := m.agent
	contentWidth := max(14, m.width-6)

	var sb strings.Builder

	// In compact mode, show clear return guidance at the top
	if m.isCompact {
		hintText := "← Press [Tab/Esc] to return"
		if contentWidth >= 44 {
			hintText = "← Press [Tab] or [Esc] to return to Agent List"
		}
		backHint := lipgloss.NewStyle().
			Bold(true).
			Foreground(theme.ColorAccent).
			Render(hintText)
		sb.WriteString(backHint + "\n\n")
	}

	// Header banner
	name := theme.AgentNameNormal.Foreground(theme.ColorPrimary).Render(a.Name)
	version := theme.AgentVersion.Render("v" + a.Version)
	license := theme.BadgeLicense.Render(a.LicenseDisplay())

	var statusBadge string
	switch {
	case m.installing:
		statusBadge = theme.BadgeInstalling.Render("⟳ INSTALLING...")
	case m.hasStatus && m.status.Installed:
		statusBadge = theme.BadgeInstalled.Render("✓ INSTALLED")
	case m.hasStatus && m.status.Installable:
		statusBadge = theme.BadgeNotInstalled.Render("○ NOT INSTALLED (Press [i] to install)")
	case m.hasStatus && m.status.Method == registry.InstallMethodNPX:
		statusBadge = theme.BadgeNPX.Render("NPX PACKAGE")
	case m.hasStatus && m.status.Method == registry.InstallMethodUVX:
		statusBadge = theme.BadgeOther.Render("UVX PACKAGE")
	}

	headerLine := fmt.Sprintf("%s  %s  %s", name, version, license)
	if statusBadge != "" {
		headerLine += "  " + statusBadge
	}
	sb.WriteString(headerLine + "\n")

	idLine := lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render("ID: " + a.ID)
	sb.WriteString(idLine + "\n\n")

	if m.installError != "" {
		errBanner := lipgloss.NewStyle().
			Foreground(theme.ColorError).
			Bold(true).
			Width(contentWidth).
			Render("⚠ Install Error: " + m.installError)
		sb.WriteString(errBanner + "\n\n")
	}

	// Description
	descStyle := lipgloss.NewStyle().
		Width(contentWidth).
		Foreground(theme.ColorTextNormal)
	sb.WriteString(descStyle.Render(a.Description) + "\n\n")

	// Divider
	divider := lipgloss.NewStyle().
		Foreground(theme.ColorBorder).
		Render(strings.Repeat("─", contentWidth))
	sb.WriteString(divider + "\n\n")

	// Metadata Table
	renderField := func(label, val string) {
		if val == "" {
			return
		}
		lbl := theme.DetailLabel.Render(label)
		v := lipgloss.NewStyle().Width(max(10, contentWidth-16)).Render(val)
		sb.WriteString(fmt.Sprintf("%s %s\n", lbl, v))
	}

	renderField("Authors", a.AuthorsSummary())
	if a.Website != "" {
		renderField("Website", a.Website)
	}
	if a.Repository != "" {
		renderField("Repository", a.Repository)
	}
	if a.LicenseURL != "" {
		renderField("License URL", a.LicenseURL)
	}

	// Local CLI / Installation status section
	if m.hasStatus {
		if m.status.Installed {
			renderField("CLI Status", "Installed ("+m.status.InstalledPath+")")
		} else if m.status.Installable {
			renderField("CLI Status", fmt.Sprintf("Not installed — press [i] to install binary for %s", registry.CurrentPlatformKey()))
		} else if m.status.Message != "" {
			renderField("CLI Status", m.status.Message)
		}
	}

	sb.WriteString("\n" + divider + "\n\n")

	// Distribution breakdown
	sb.WriteString(theme.DetailHeader.Render("Distribution & Execution") + "\n\n")

	if pkg, args, env, ok := a.GetNPXDistribution(); ok {
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ColorSecondary).Render("NPX Package: ") + pkg + "\n")
		if len(args) > 0 {
			sb.WriteString(lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render("Default Args: ") + strings.Join(args, " ") + "\n")
		}
		if len(env) > 0 {
			sb.WriteString(lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render("Env: "))
			var envPairs []string
			for k, v := range env {
				envPairs = append(envPairs, fmt.Sprintf("%s=%s", k, v))
			}
			sb.WriteString(strings.Join(envPairs, ", ") + "\n")
		}
		sb.WriteString("\n")
	}

	platforms := a.GetBinaryPlatforms()
	if len(platforms) > 0 {
		currentPlat := registry.CurrentPlatformKey()
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ColorSecondary).Render("Supported Binary Platforms:\n"))
		for _, p := range platforms {
			if p == currentPlat {
				sb.WriteString(fmt.Sprintf("  • %s (current host)\n", p))
			} else {
				sb.WriteString(fmt.Sprintf("  • %s\n", p))
			}
		}
		sb.WriteString("\n")
	}

	// Quick execution box
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ColorTextMuted).Render("Execution Command:") + "\n")
	execHint := a.RunCommandHint()
	if m.hasStatus && m.status.Installed && m.status.InstalledPath != "" {
		if len(m.status.Args) > 0 {
			execHint = fmt.Sprintf("%s %s", m.status.InstalledPath, strings.Join(m.status.Args, " "))
		} else {
			execHint = m.status.InstalledPath
		}
	}
	cmdBox := theme.DetailCodeBox.Width(contentWidth).Render(execHint)
	sb.WriteString(cmdBox + "\n")

	m.viewport.SetContent(sb.String())
}

// Update processes Bubble Tea events (scrolling).
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.isFocused {
		return m, nil
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// View renders the detail panel.
func (m Model) View() string {
	boxStyle := theme.PanelBox
	titleStyle := theme.PanelTitle
	if m.isFocused {
		boxStyle = theme.ActivePanelBox
		titleStyle = theme.ActivePanelTitle
	}

	innerBoxWidth := max(16, m.width-2)
	innerBoxHeight := max(1, m.height-2)

	title := titleStyle.Render(" Agent Inspector ")
	body := m.viewport.View()

	return boxStyle.Width(innerBoxWidth).Height(innerBoxHeight).Render(title + "\n" + body)
}
