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

// AppOption configures an App instance.
type AppOption func(*App)

// WithInstaller overrides the default SDK Installer used by the TUI.
func WithInstaller(installer *registry.Installer) AppOption {
	return func(a *App) {
		if installer != nil {
			a.installer = installer
		}
	}
}

// App is the root Bubble Tea model.
type App struct {
	client      *registry.Client
	installer   *registry.Installer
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
func NewApp(client *registry.Client, opts ...AppOption) App {
	if client == nil {
		client = registry.NewClient()
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(theme.ColorAccent)

	app := App{
		client:      client,
		installer:   registry.NewInstaller(registry.WithRegistryClient(client)),
		header:      header.New(),
		filter:      filter.New(),
		list:        list.New(),
		detail:      detail.New(),
		footer:      footer.New(),
		spinner:     sp,
		activePanel: PanelList,
		loading:     true,
	}
	for _, opt := range opts {
		opt(&app)
	}
	return app
}

// isCompact determines if the terminal is too small for side-by-side mode.
func (a App) isCompact() bool {
	return a.width < 90 || a.height < 20
}

// fetchRegistryCmd fetches the ACP registry asynchronously from the endpoint
// and checks local CLI installation status via the SDK Installer.
func (a App) fetchRegistryCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		reg, err := a.client.Fetch(ctx)
		var statuses map[string]registry.InstallStatus
		if err == nil && reg != nil && a.installer != nil {
			statuses = a.installer.CheckAll(reg.Agents)
		}
		return RegistryFetchedMsg{
			Registry: reg,
			Statuses: statuses,
			Err:      err,
		}
	}
}

// installAgentCmd runs an asynchronous binary installation via the SDK Installer.
func (a App) installAgentCmd(agent registry.Agent) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		res, err := a.installer.Install(ctx, agent)
		var st registry.InstallStatus
		if res != nil {
			st = res.Status
		} else if a.installer != nil {
			st = a.installer.CheckAgent(agent)
		}
		return AgentInstalledMsg{
			AgentID: agent.ID,
			Result:  res,
			Status:  st,
			Err:     err,
		}
	}
}

func (a *App) syncDetailSelection() {
	sel := a.list.Selected()
	if sel == nil {
		a.detail.SetAgent(nil)
		return
	}
	st, ok := a.list.Status(sel.ID)
	installing := a.list.IsInstalling(sel.ID)
	a.detail.SetAgentWithStatus(sel, st, ok, installing)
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
			statuses := msg.Statuses
			if statuses == nil && a.installer != nil {
				statuses = a.installer.CheckAll(msg.Registry.Agents)
			}
			a.list.SetStatuses(statuses)
			a.list.SetAgents(msg.Registry.Agents)
			a.header.SetStatus(len(msg.Registry.Agents), true, false)
			a.header.SetInstalledCount(a.list.InstalledCount())
			a.syncDetailSelection()
		}

	case AgentInstalledMsg:
		a.list.SetInstalling(msg.AgentID, false)
		if msg.Err != nil {
			a.footer.SetNotification(fmt.Sprintf("✗ Install failed (%s): %v", msg.AgentID, msg.Err), true)
			if sel := a.list.Selected(); sel != nil && sel.ID == msg.AgentID {
				a.detail.SetInstallError(msg.Err.Error())
			}
		} else {
			a.list.SetAgentStatus(msg.AgentID, msg.Status)
			a.header.SetInstalledCount(a.list.InstalledCount())
			a.footer.SetNotification(fmt.Sprintf("✓ Installed %s to %s", msg.AgentID, msg.Status.InstalledPath), false)
			if sel := a.list.Selected(); sel != nil && sel.ID == msg.AgentID {
				a.detail.SetInstallError("")
			}
		}
		a.syncDetailSelection()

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
				a.syncDetailSelection()
			default:
				var cmd tea.Cmd
				a.filter, cmd = a.filter.Update(msg)
				cmds = append(cmds, cmd)
				a.list.SetFilter(a.filter.Value())
				a.syncDetailSelection()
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

		case "i":
			sel := a.list.Selected()
			if sel == nil || a.installer == nil {
				return a, nil
			}
			if a.list.IsInstalling(sel.ID) {
				return a, nil
			}
			st, ok := a.list.Status(sel.ID)
			if ok && !st.Installable {
				if st.Installed {
					a.footer.SetNotification(fmt.Sprintf("✓ %s is already installed at %s", sel.Name, st.InstalledPath), false)
				} else if st.Method == registry.InstallMethodNPX {
					a.footer.SetNotification(fmt.Sprintf("ℹ %s runs via npx (%s)", sel.Name, sel.RunCommandHint()), false)
				} else if st.Method == registry.InstallMethodUVX {
					a.footer.SetNotification(fmt.Sprintf("ℹ %s runs via uvx (%s)", sel.Name, sel.RunCommandHint()), false)
				} else {
					a.footer.SetNotification(fmt.Sprintf("✗ %s has no binary archive for %s", sel.Name, a.installer.Platform()), true)
				}
				return a, nil
			}
			a.list.SetInstalling(sel.ID, true)
			a.detail.SetInstallError("")
			a.footer.SetNotification(fmt.Sprintf("⟳ Installing %s...", sel.Name), false)
			a.syncDetailSelection()
			return a, a.installAgentCmd(*sel)

		case "enter":
			// If in List panel, Enter inspects the selected agent
			if a.activePanel == PanelList {
				a.activePanel = PanelDetail
				a.list.SetFocused(false)
				a.detail.SetFocused(true)
				a.syncDetailSelection()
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
			a.footer.SetNotification("", false)
			cmds = append(cmds, a.spinner.Tick, a.fetchRegistryCmd())
		}
	}

	// Update list or detail based on focus
	if a.activePanel == PanelList {
		var cmd tea.Cmd
		a.list, cmd = a.list.Update(msg)
		cmds = append(cmds, cmd)
		a.syncDetailSelection()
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
