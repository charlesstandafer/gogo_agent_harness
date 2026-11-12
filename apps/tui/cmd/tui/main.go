package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui"
)

func main() {
	registryURL := flag.String("url", registry.DefaultRegistryURL, "ACP Registry JSON endpoint URL")
	flag.Parse()

	var opts []registry.ClientOption
	if *registryURL != "" {
		opts = append(opts, registry.WithURL(*registryURL))
	}

	client := registry.NewClient(opts...)
	app := ui.NewApp(client)

	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running Gogo Agent Harness TUI: %v\n", err)
		os.Exit(1)
	}
}
