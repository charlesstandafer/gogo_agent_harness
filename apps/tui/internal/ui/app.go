package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/detail"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/filter"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/footer"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/header"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/components/list"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui/theme"
)

// App is the root Bubble Tea model.
type App struct {
	client      *registry.Client
	header      header.Model
	filter      filter.Model
	list        list.Model
	detail      detail.Model
	footer      footer.Model
	spinner     spinner.Model
	activePanel ActivePanel
	width       int
	height      int
	loading     bool
	ready       bool
	fetchErr    error
}

// NewApp initializes the root application model.
func NewApp(client *registry.Client) App {
	if client == nil {
		client = registry.NewClient()
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(theme.ColorAccent)

	return App{
		client:      client,
		header:      header.New(),
		filter:      filter.New(),
		list:        list.New(),
		detail:      detail.New(),
		footer:      footer.New(),
		spinner:     sp,
		activePanel: PanelList,
		loading:     true,
	}
}

// isCompact determines if the terminal is too small for side-by-side mode.
func (a App) isCompact() bool {
	return a.width < 90 || a.height < 20
}

// fetchRegistryCmd fetches the ACP registry asynchronously from the endpoint.
func (a App) fetchRegistryCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		reg, err := a.client.Fetch(ctx)
		return RegistryFetchedMsg{
			Registry: reg,
			Err:      err,
		}
	}
}

// Init begins spinner animation and kicks off the initial registry fetch.
func (a App) Init() tea.Cmd {
	return tea.Batch(
		a.spinner.Tick,
		a.fetchRegistryCmd(),
	)
}

// Update handles incoming events and delegates to focused sub-components.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a.ready = true
		a.recalculateLayout()

	case RegistryFetchedMsg:
		a.loading = false
		if msg.Err != nil {
			a.fetchErr = msg.Err
			a.header.SetStatus(0, false, true)
		} else if msg.Registry != nil {
			a.fetchErr = nil
			a.header.SetStatus(len(msg.Registry.Agents), true, false)
			a.list.SetAgents(msg.Registry.Agents)
			a.detail.SetAgent(a.list.Selected())
		}

	case spinner.TickMsg:
		if a.loading {
			var cmd tea.Cmd
			a.spinner, cmd = a.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}

	case tea.KeyMsg:
		// If search filter is active, route all keystrokes to filter
		if a.filter.Active {
			switch msg.String() {
			case "enter":
				a.filter.Blur()
			case "esc":
				a.filter.Reset()
				a.list.SetFilter("")
				a.detail.SetAgent(a.list.Selected())
			default:
				var cmd tea.Cmd
				a.filter, cmd = a.filter.Update(msg)
				cmds = append(cmds, cmd)
				a.list.SetFilter(a.filter.Value())
				a.detail.SetAgent(a.list.Selected())
			}
			return a, tea.Batch(cmds...)
		}

		// Global keybindings
		switch msg.String() {
		case "ctrl+c", "q":
			return a, tea.Quit

		case "/":
			cmd := a.filter.Focus()
			a.recalculateLayout()
			return a, cmd

		case "enter":
			// If in List panel, Enter inspects the selected agent
			if a.activePanel == PanelList {
				a.activePanel = PanelDetail
				a.list.SetFocused(false)
				a.detail.SetFocused(true)
				a.detail.SetAgent(a.list.Selected())
				a.footer.SetState(false, true, a.isCompact())
				return a, nil
			}

		case "esc":
			// In Detail panel, Esc returns focus to List
			if a.activePanel == PanelDetail {
				a.activePanel = PanelList
				a.list.SetFocused(true)
				a.detail.SetFocused(false)
				a.footer.SetState(false, false, a.isCompact())
				return a, nil
			}

		case "tab":
			if a.activePanel == PanelList {
				a.activePanel = PanelDetail
				a.list.SetFocused(false)
				a.detail.SetFocused(true)
			} else {
				a.activePanel = PanelList
				a.list.SetFocused(true)
				a.detail.SetFocused(false)
			}
			a.footer.SetState(false, a.activePanel == PanelDetail, a.isCompact())
			return a, nil

		case "r":
			a.loading = true
			a.fetchErr = nil
			cmds = append(cmds, a.spinner.Tick, a.fetchRegistryCmd())
		}
	}

	// Update list or detail based on focus
	if a.activePanel == PanelList {
		var cmd tea.Cmd
		a.list, cmd = a.list.Update(msg)
		cmds = append(cmds, cmd)
		a.detail.SetAgent(a.list.Selected())
	} else {
		var cmd tea.Cmd
		a.detail, cmd = a.detail.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

func (a *App) recalculateLayout() {
	if a.width <= 0 || a.height <= 0 {
		return
	}

	headerCompact := a.height < 18
	a.header.SetCompact(headerCompact)
	a.header.SetWidth(a.width)
	a.footer.SetWidth(a.width)
	a.filter.SetWidth(a.width)
	a.footer.SetState(a.filter.Active, a.activePanel == PanelDetail, a.isCompact())
	a.detail.SetCompact(a.isCompact())

	headerHeight := 2
	if headerCompact {
		headerHeight = 1
	}

	footerHeight := 1
	filterHeight := 0
	if a.filter.Active || a.filter.Value() != "" {
		filterHeight = 3
	}

	mainHeight := a.height - headerHeight - footerHeight - filterHeight
	if mainHeight < 4 {
		mainHeight = 4
	}

	if a.isCompact() {
		// Full-width layout for compact / small terminals
		fullWidth := max(20, a.width)
		a.list.SetSize(fullWidth, mainHeight)
		a.detail.SetSize(fullWidth, mainHeight)
	} else {
		// Dual-pane side-by-side layout for standard / wide screens
		listWidth := int(float64(a.width) * 0.48)
		detailWidth := a.width - listWidth - 1

		if listWidth < 25 {
			listWidth = 25
		}
		if detailWidth < 25 {
			detailWidth = 25
		}

		a.list.SetSize(listWidth, mainHeight)
		a.detail.SetSize(detailWidth, mainHeight)
	}
}

// View renders the complete TUI screen.
func (a App) View() string {
	if !a.ready {
		return "Initializing Gogo Agent Harness..."
	}

	var sections []string

	// 1. Header
	sections = append(sections, a.header.View())

	// 2. Search / Filter bar (if active or has search term)
	filterView := a.filter.View()
	if filterView != "" {
		sections = append(sections, filterView)
	}

	// 3. Main content or loading/error state
	if a.fetchErr != nil {
		errBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(theme.ColorError).
			Padding(2, 4).
			Width(max(30, a.width-4)).
			Render(fmt.Sprintf("❌ Failed to fetch registry from endpoint\n\nEndpoint: %s\nError: %v\n\nPress [r] to retry, or [q] to quit.", a.client.URL(), a.fetchErr))
		sections = append(sections, errBox)
	} else if a.loading && a.list.Count() == 0 {
		loadingMsg := lipgloss.NewStyle().
			Foreground(theme.ColorAccent).
			Padding(4, 2).
			Render(a.spinner.View() + " Fetching ACP Registry from " + a.client.URL() + "...")
		sections = append(sections, loadingMsg)
	} else if a.isCompact() {
		// In compact mode, show only the currently active panel (either List or Detail)
		if a.activePanel == PanelDetail {
			sections = append(sections, a.detail.View())
		} else {
			sections = append(sections, a.list.View())
		}
	} else {
		// In side-by-side mode, show both panels
		splitView := lipgloss.JoinHorizontal(lipgloss.Top, a.list.View(), a.detail.View())
		sections = append(sections, splitView)
	}

	// 4. Footer
	sections = append(sections, a.footer.View())

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}
