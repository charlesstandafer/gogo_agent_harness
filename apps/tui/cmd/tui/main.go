package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/config"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/ui"
)

func main() {
	registryURL := flag.String("url", registry.DefaultRegistryURL, "ACP Registry JSON endpoint URL")
	gogoDir := flag.String("gogo-dir", "", "Gogo config directory (defaults to ~/.gogo or $GOGO_HOME)")
	flag.Parse()

	var opts []registry.ClientOption
	if *registryURL != "" {
		opts = append(opts, registry.WithURL(*registryURL))
	}

	var (
		store *config.Store
		err   error
	)
	if *gogoDir != "" {
		store, err = config.NewStore(*gogoDir)
	} else {
		store, err = config.DefaultStore()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing Gogo config store: %v\n", err)
		os.Exit(1)
	}
	if _, err := store.LoadOrInit(); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading Gogo config (%s): %v\n", store.Path(), err)
		os.Exit(1)
	}

	client := registry.NewClient(opts...)
	app := ui.NewApp(client, ui.WithConfigStore(store))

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
