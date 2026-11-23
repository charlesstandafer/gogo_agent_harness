package list

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// Model represents the agent list panel with pagination and responsive column scaling.
type Model struct {
	allAgents   []registry.Agent
	items       []registry.Agent
	statuses    map[string]registry.InstallStatus
	installing  map[string]bool
	cursor      int
	width       int
	height      int
	isFocused   bool
	filterQuery string
}

// New creates a new List model.
func New() Model {
	return Model{
		isFocused:  true,
		statuses:   make(map[string]registry.InstallStatus),
		installing: make(map[string]bool),
	}
}

// SetAgents sets the full agent catalog.
func (m *Model) SetAgents(agents []registry.Agent) {
	m.allAgents = agents
	m.applyFilter()
}

// SetStatuses updates the installation status map for all agents.
func (m *Model) SetStatuses(statuses map[string]registry.InstallStatus) {
	if statuses == nil {
		m.statuses = make(map[string]registry.InstallStatus)
		return
	}
	m.statuses = statuses
}

// SetAgentStatus updates the installation status for a single agent.
func (m *Model) SetAgentStatus(agentID string, st registry.InstallStatus) {
	if m.statuses == nil {
		m.statuses = make(map[string]registry.InstallStatus)
	}
	m.statuses[agentID] = st
}

// Status returns the InstallStatus for a given agent ID.
func (m Model) Status(agentID string) (registry.InstallStatus, bool) {
	if m.statuses == nil {
		return registry.InstallStatus{}, false
	}
	st, ok := m.statuses[agentID]
	return st, ok
}

// SetInstalling marks whether an agent is currently being downloaded/installed.
func (m *Model) SetInstalling(agentID string, inProgress bool) {
	if m.installing == nil {
		m.installing = make(map[string]bool)
	}
	if inProgress {
		m.installing[agentID] = true
	} else {
		delete(m.installing, agentID)
	}
}

// IsInstalling reports whether an agent installation is currently in progress.
func (m Model) IsInstalling(agentID string) bool {
	return m.installing != nil && m.installing[agentID]
}

// InstalledCount returns the total number of installed agents in the full catalog.
func (m Model) InstalledCount() int {
	count := 0
	for _, a := range m.allAgents {
		if st, ok := m.statuses[a.ID]; ok && st.Installed {
			count++
		}
	}
	return count
}

// SetFilter filters the agent list.
func (m *Model) SetFilter(q string) {
	m.filterQuery = q
	m.applyFilter()
}

func (m *Model) applyFilter() {
	if m.filterQuery == "" {
		m.items = m.allAgents
	} else {
		q := strings.TrimSpace(strings.ToLower(m.filterQuery))
		var filtered []registry.Agent
		for _, a := range m.allAgents {
			st := m.statuses[a.ID]
			if q == "installed" && st.Installed {
				filtered = append(filtered, a)
				continue
			}
			if a.MatchesFilter(m.filterQuery) {
				filtered = append(filtered, a)
			}
		}
		m.items = filtered
	}

	if m.cursor >= len(m.items) {
		m.cursor = max(0, len(m.items)-1)
	}
}

// SetSize updates dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// SetFocused sets whether this panel has active input focus.
func (m *Model) SetFocused(focused bool) {
	m.isFocused = focused
}

// Selected returns the currently highlighted agent, or nil if empty.
func (m Model) Selected() *registry.Agent {
	if len(m.items) == 0 || m.cursor < 0 || m.cursor >= len(m.items) {
		return nil
	}
	return &m.items[m.cursor]
}

// Count returns number of filtered agents.
func (m Model) Count() int {
	return len(m.items)
}

// Cursor returns the current cursor index.
func (m Model) Cursor() int {
	return m.cursor
}

// paginationHeight returns how many lines the pagination bar consumes.
// For short heights or narrow widths, a 1-line footer preserves rows for data.
func (m Model) paginationHeight() int {
	if m.height >= 14 && m.width >= 45 {
		return 2 // 1 line border divider + 1 line footer controls
	}
	return 1 // 1 line footer controls
}

// PageSize calculates how many agent rows fit in the current panel height.
func (m Model) PageSize() int {
	// Panel chrome = 2 (top + bottom box border) + 1 (title line) + paginationHeight
	chrome := 3 + m.paginationHeight()
	ps := m.height - chrome
	if ps < 1 {
		return 1
	}
	return ps
}

// TotalPages returns total number of pages.
func (m Model) TotalPages() int {
	if len(m.items) == 0 {
		return 1
	}
	ps := m.PageSize()
	return (len(m.items) + ps - 1) / ps
}

// CurrentPage returns current 0-indexed page.
func (m Model) CurrentPage() int {
	ps := m.PageSize()
	if ps <= 0 {
		return 0
	}
	return m.cursor / ps
}

// Update handles navigation and pagination key events.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.isFocused || len(m.items) == 0 {
		return m, nil
	}

	ps := m.PageSize()

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		// Vertical cursor navigation
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			m.cursor = max(0, len(m.items)-1)

		// Page navigation
		case "left", "h", "p", "[", "pgup":
			m.cursor = max(0, m.cursor-ps)
		case "right", "l", "n", "]", "pgdown":
			m.cursor = min(len(m.items)-1, m.cursor+ps)
		}
	}

	return m, nil
}

// View renders the agent list panel with responsive columns and pagination bar.
func (m Model) View() string {
	boxStyle := theme.PanelBox
	titleStyle := theme.PanelTitle
	if m.isFocused {
		boxStyle = theme.ActivePanelBox
		titleStyle = theme.ActivePanelTitle
	}

	usableWidth := max(16, m.width-4)
	innerBoxWidth := max(18, m.width-2)
	innerBoxHeight := max(3, m.height-2)

	installedTotal := m.InstalledCount()

	var title string
	if m.filterQuery != "" {
		title = titleStyle.Render(fmt.Sprintf(" Agents (%d/%d match '%s') ", len(m.items), len(m.allAgents), m.filterQuery))
	} else if installedTotal > 0 {
		title = titleStyle.Render(fmt.Sprintf(" Agents (%d total • %d installed) ", len(m.items), installedTotal))
	} else {
		title = titleStyle.Render(fmt.Sprintf(" Agents (%d total) ", len(m.items)))
	}

	if len(m.items) == 0 {
		emptyMsg := lipgloss.NewStyle().
			Foreground(theme.ColorTextMuted).
			Padding(1, 1).
			Render("No agents match the current filter.\nPress [Esc] to clear filter.")
		return boxStyle.Width(innerBoxWidth).Height(innerBoxHeight).Render(title + "\n" + emptyMsg)
	}

	ps := m.PageSize()
	page := m.CurrentPage()
	totalPages := m.TotalPages()

	start := page * ps
	end := min(len(m.items), start+ps)

	var rows []string
	for i := start; i < end; i++ {
		agent := m.items[i]
		isSelected := i == m.cursor
		rows = append(rows, m.renderRow(agent, isSelected, usableWidth))
	}

	// Fill vertical space up to pageSize so layout remains stable
	for len(rows) < ps {
		rows = append(rows, lipgloss.NewStyle().Width(usableWidth).Render(""))
	}

	// Render Pagination Bar
	paginationBar := m.renderPaginationBar(page, totalPages, start, end, usableWidth)

	body := strings.Join(rows, "\n") + "\n" + paginationBar
	return boxStyle.Width(innerBoxWidth).Height(innerBoxHeight).Render(title + "\n" + body)
}

// renderRow formats an agent row with dynamic column scaling based on available width.
func (m Model) renderRow(agent registry.Agent, isSelected bool, availableWidth int) string {
	rowStyle := theme.RowNormal
	nameStyle := theme.AgentNameNormal
	if isSelected {
		rowStyle = theme.RowSelected
		nameStyle = theme.AgentNameSelected
	}

	// 1. Distribution & Installation badge
	var badgeStr string
	distTypes := agent.DistributionTypes()
	var distBadge string
	if len(distTypes) > 0 {
		switch distTypes[0] {
		case "npx":
			distBadge = theme.BadgeNPX.Render("npx")
		case "binary":
			distBadge = theme.BadgeBinary.Render("bin")
		default:
			distBadge = theme.BadgeOther.Render(truncate(distTypes[0], 4))
		}
	}

	st, hasStatus := m.statuses[agent.ID]
	isInst := m.IsInstalling(agent.ID)

	if isInst {
		instBadge := theme.BadgeInstalling.Render("…")
		if distBadge != "" && availableWidth >= 38 {
			badgeStr = instBadge + " " + distBadge
		} else {
			badgeStr = instBadge
		}
	} else if hasStatus && st.Installed {
		instBadge := theme.BadgeInstalled.Render("✓")
		if distBadge != "" {
			badgeStr = instBadge + " " + distBadge
		} else {
			badgeStr = instBadge
		}
	} else {
		badgeStr = distBadge
	}
	badgeWidth := lipgloss.Width(badgeStr)

	// Indicator prefix (2 columns)
	indicator := "  "
	if isSelected {
		indicator = "▸ "
	}
	indWidth := 2

	var rowContent string
	switch {
	case availableWidth < 38:
		// Level 1: Ultra-compact [indicator] Name [badge]
		overhead := indWidth + badgeWidth
		if badgeWidth > 0 {
			overhead++ // gap
		}
		nameWidth := max(4, availableWidth-overhead)
		nameCell := nameStyle.Width(nameWidth).MaxWidth(nameWidth).Render(truncate(agent.Name, nameWidth))
		if badgeWidth > 0 {
			rowContent = indicator + nameCell + " " + badgeStr
		} else {
			rowContent = indicator + nameCell
		}

	case availableWidth < 56:
		// Level 2: Compact [indicator] Name Version [badge]
		verWidth := 7
		overhead := indWidth + verWidth + badgeWidth + 2 // 2 gaps
		nameWidth := max(6, availableWidth-overhead)
		nameCell := nameStyle.Width(nameWidth).MaxWidth(nameWidth).Render(truncate(agent.Name, nameWidth))
		verStr := theme.AgentVersion.Width(verWidth).MaxWidth(verWidth).Render(truncate("v"+agent.Version, verWidth))
		if badgeWidth > 0 {
			rowContent = indicator + nameCell + " " + verStr + " " + badgeStr
		} else {
			rowContent = indicator + nameCell + " " + verStr
		}

	case availableWidth < 76:
		// Level 3: Medium [indicator] Name Version ID [badge]
		nameWidth := 18
		verWidth := 7
		overhead := indWidth + nameWidth + verWidth + badgeWidth + 4 // gaps
		idWidth := max(6, availableWidth-overhead)
		nameCell := nameStyle.Width(nameWidth).MaxWidth(nameWidth).Render(truncate(agent.Name, nameWidth))
		verStr := theme.AgentVersion.Width(verWidth).MaxWidth(verWidth).Render(truncate("v"+agent.Version, verWidth))
		idCell := lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Width(idWidth).MaxWidth(idWidth).Render(truncate(agent.ID, idWidth))
		if badgeWidth > 0 {
			rowContent = indicator + nameCell + " " + verStr + " " + idCell + " " + badgeStr
		} else {
			rowContent = indicator + nameCell + " " + verStr + " " + idCell
		}

	default:
		// Level 4: Wide [indicator] Name Version ID Authors [badge]
		nameWidth := 20
		verWidth := 7
		idWidth := 16
		overhead := indWidth + nameWidth + verWidth + idWidth + badgeWidth + 5 // gaps
		authorWidth := max(6, availableWidth-overhead)
		nameCell := nameStyle.Width(nameWidth).MaxWidth(nameWidth).Render(truncate(agent.Name, nameWidth))
		verStr := theme.AgentVersion.Width(verWidth).MaxWidth(verWidth).Render(truncate("v"+agent.Version, verWidth))
		idCell := lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Width(idWidth).MaxWidth(idWidth).Render(truncate(agent.ID, idWidth))
		authorCell := lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Width(authorWidth).MaxWidth(authorWidth).Render(truncate(agent.AuthorsSummary(), authorWidth))
		if badgeWidth > 0 {
			rowContent = indicator + nameCell + " " + verStr + " " + idCell + " " + authorCell + " " + badgeStr
		} else {
			rowContent = indicator + nameCell + " " + verStr + " " + idCell + " " + authorCell
		}
	}

	return rowStyle.Width(availableWidth).MaxWidth(availableWidth).Render(rowContent)
}

// renderPaginationBar formats a clean footer showing current page, item count, and pagination controls.
func (m Model) renderPaginationBar(page, totalPages, start, end, width int) string {
	var prevPill string
	if page > 0 {
		prevPill = theme.HelpKey.Render("◄ [p]")
	} else {
		prevPill = lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render("◄ [p]")
	}

	var nextPill string
	if page < totalPages-1 {
		nextPill = theme.HelpKey.Render("[n] ►")
	} else {
		nextPill = lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render("[n] ►")
	}

	var info string
	switch {
	case width < 38:
		// Ultra-narrow: e.g. ◄ [p] 1/4 [n] ►
		info = lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render(fmt.Sprintf("%d/%d", page+1, totalPages))
		barContent := fmt.Sprintf("%s %s %s", prevPill, info, nextPill)
		return lipgloss.NewStyle().Width(width).MaxWidth(width).Align(lipgloss.Center).Render(barContent)

	case width < 60:
		// Compact: ◄ [p] Page 1/4 (1-10 of 38) [n] ►
		info = lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render(fmt.Sprintf("Page %d/%d (%d-%d of %d)", page+1, totalPages, start+1, end, len(m.items)))
		barContent := fmt.Sprintf("%s %s %s", prevPill, info, nextPill)
		if m.paginationHeight() == 2 {
			return lipgloss.NewStyle().
				Width(width).
				MaxWidth(width).
				Align(lipgloss.Center).
				Border(lipgloss.Border{Top: "─"}, true, false, false, false).
				BorderForeground(theme.ColorBorder).
				Render(barContent)
		}
		return lipgloss.NewStyle().Width(width).MaxWidth(width).Align(lipgloss.Center).Render(barContent)

	default:
		// Full width: ◄ [p] Prev  •  Page 1/4 (1-10 of 38)  •  [n] Next ►
		info = lipgloss.NewStyle().Foreground(theme.ColorTextMuted).Render(fmt.Sprintf("Page %d/%d (%d-%d of %d)", page+1, totalPages, start+1, end, len(m.items)))
		barContent := fmt.Sprintf("%s Prev   •   %s   •   Next %s", prevPill, info, nextPill)
		if m.paginationHeight() == 2 {
			return lipgloss.NewStyle().
				Width(width).
				MaxWidth(width).
				Align(lipgloss.Center).
				Border(lipgloss.Border{Top: "─"}, true, false, false, false).
				BorderForeground(theme.ColorBorder).
				Render(barContent)
		}
		return lipgloss.NewStyle().Width(width).MaxWidth(width).Align(lipgloss.Center).Render(barContent)
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
