package ui

import (
	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
)

// RegistryFetchedMsg is emitted when the async registry fetch finishes.
type RegistryFetchedMsg struct {
	Registry *registry.Registry
	Err      error
}

// SelectAgentMsg is emitted when a user selects an agent from the list.
type SelectAgentMsg struct {
	Agent *registry.Agent
}

// ActivePanel designates which split-pane currently has keyboard focus.
type ActivePanel int

const (
	PanelList ActivePanel = iota
	PanelDetail
)
