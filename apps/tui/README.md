# Gogo Agent Harness TUI

A modular terminal interface for browsing the **Agent Client Protocol (ACP) Registry** and orchestrating multi-agent systems, built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

Inspired by modern terminal dashboards like [`superfile`](https://github.com/yorukot/superfile) and [`gh-dash`](https://github.com/dlvhdr/gh-dash).

---

## Architecture & Layout

The TUI is built using a clean, componentized model hierarchy that directly fetches from the ACP Registry endpoint:

```
apps/tui/
├── cmd/tui/main.go               # Entry point
├── internal/
│   ├── registry/
│   │   ├── client.go             # Registry client (Live HTTP fetch from endpoint)
│   │   └── types.go              # Registry, Agent, Distribution domain models
│   └── ui/
│       ├── app.go                # Root Bubble Tea model orchestrator
│       ├── messages.go           # UI messages & panel definitions
│       ├── theme/theme.go        # Tokyo Night / Catppuccin Lip Gloss styles
│       └── components/
│           ├── header/           # Brand bar, endpoint status & agent count
│           ├── list/             # Master agent list with cursor & scroll
│           ├── detail/           # Inspector panel with rich metadata & execution hints
│           ├── filter/           # Real-time search/filter input (`/`)
│           └── footer/           # Keyboard shortcut helper bar
```

---

## Keyboard Navigation

| Key | Action |
|---|---|
| `↑` / `k` | Move cursor up |
| `↓` / `j` | Move cursor down |
| `Home` / `g` | Jump to top |
| `End` / `G` | Jump to bottom |
| `PgUp` / `PgDn` | Scroll page up / down |
| `Tab` | Switch focus between **Agent List** and **Inspector** |
| `i` | Install selected agent binary (to `~/.local/bin`) |
| `/` | Open search / filter bar (type `installed` to filter installed CLIs) |
| `Esc` | Clear filter / return to list |
| `r` | Refresh registry & re-probe installed CLIs |
| `q` / `Ctrl+C` | Quit |

---

## Running the TUI

```bash
# Run directly from the ACP registry endpoint
go run ./apps/tui/cmd/tui

# Or run with a custom registry endpoint
go run ./apps/tui/cmd/tui --url https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json
```
