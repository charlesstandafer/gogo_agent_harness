package theme

import (
	"github.com/charmbracelet/lipgloss"
)

// Palette defines the modern dark aesthetic for Gogo Agent Harness (Tokyo Night inspired).
var (
	ColorPrimary      = lipgloss.Color("#7aa2f7") // Electric Blue
	ColorSecondary    = lipgloss.Color("#bb9af7") // Neon Lilac
	ColorAccent       = lipgloss.Color("#7dcfff") // Cyan
	ColorSuccess      = lipgloss.Color("#9ece6a") // Soft Emerald
	ColorWarning      = lipgloss.Color("#e0af68") // Warm Amber
	ColorError        = lipgloss.Color("#f7768e") // Coral Red
	ColorBgBase       = lipgloss.Color("#16161e") // Dark obsidian
	ColorBgCard       = lipgloss.Color("#1f2335") // Subtle card bg
	ColorBgSelected   = lipgloss.Color("#292e42") // Selected row highlight
	ColorBorder       = lipgloss.Color("#3b4261") // Inactive border
	ColorBorderActive = lipgloss.Color("#7aa2f7") // Focused border
	ColorTextMuted    = lipgloss.Color("#565f89") // Muted gray
	ColorTextNormal   = lipgloss.Color("#c0caf5") // Main text
	ColorTextBright   = lipgloss.Color("#ffffff") // Bold white
	ColorTextDark     = lipgloss.Color("#15161e") // Dark text for contrast pills
)

// Styles for TUI components.
var (
	// Brand / Header styles
	BrandBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextDark).
			Background(ColorPrimary).
			Padding(0, 1)

	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextBright).
			Padding(0, 1)

	SubTitleStyle = lipgloss.NewStyle().
			Foreground(ColorTextMuted)

	LiveBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextDark).
			Background(ColorSuccess).
			Padding(0, 1)

	CountBadge = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Bold(true)

	// Panel borders (like superfile and gh-dash)
	PanelBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)

	ActivePanelBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorderActive).
			Padding(0, 1)

	PanelTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary).
			Padding(0, 1)

	ActivePanelTitle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorAccent).
				Padding(0, 1)

	// List Row styles
	RowNormal = lipgloss.NewStyle().
			Foreground(ColorTextNormal)

	RowSelected = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextBright).
			Background(ColorBgSelected)

	AgentNameSelected = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorAccent)

	AgentNameNormal = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextBright)

	AgentVersion = lipgloss.NewStyle().
			Foreground(ColorSecondary)

	// Badges
	BadgeNPX = lipgloss.NewStyle().
			Foreground(ColorTextDark).
			Background(ColorPrimary).
			Bold(true).
			Padding(0, 1)

	BadgeBinary = lipgloss.NewStyle().
			Foreground(ColorTextDark).
			Background(ColorSecondary).
			Bold(true).
			Padding(0, 1)

	BadgeOther = lipgloss.NewStyle().
			Foreground(ColorTextDark).
			Background(ColorTextMuted).
			Bold(true).
			Padding(0, 1)

	BadgeLicense = lipgloss.NewStyle().
			Foreground(ColorTextMuted).
			Background(ColorBgCard).
			Padding(0, 1)

	BadgeInstalled = lipgloss.NewStyle().
			Foreground(ColorTextDark).
			Background(ColorSuccess).
			Bold(true).
			Padding(0, 1)

	BadgeInstalling = lipgloss.NewStyle().
			Foreground(ColorTextDark).
			Background(ColorWarning).
			Bold(true).
			Padding(0, 1)

	BadgeNotInstalled = lipgloss.NewStyle().
				Foreground(ColorTextMuted).
				Background(ColorBgCard).
				Padding(0, 1)

	// Search bar
	SearchPrompt = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent).
			Padding(0, 1)

	SearchBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorAccent).
			Padding(0, 1)

	// Detail view styles
	DetailHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary)

	DetailLabel = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorTextMuted).
			Width(14)

	DetailValue = lipgloss.NewStyle().
			Foreground(ColorTextNormal)

	DetailCodeBox = lipgloss.NewStyle().
			Background(ColorBgCard).
			Foreground(ColorSuccess).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)

	// Footer help key pills
	HelpKey = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorPrimary)

	HelpDesc = lipgloss.NewStyle().
			Foreground(ColorTextMuted)
)
