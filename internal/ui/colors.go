package ui

import "github.com/charmbracelet/lipgloss"

// Color palette
var (
	ColorPrimary   = lipgloss.Color("#7C3AED") // Purple
	ColorSuccess   = lipgloss.Color("#10B981") // Green
	ColorWarning   = lipgloss.Color("#F59E0B") // Amber
	ColorDanger    = lipgloss.Color("#EF4444") // Red
	ColorInfo      = lipgloss.Color("#3B82F6") // Blue
	ColorMuted     = lipgloss.Color("#6B7280") // Gray
	ColorHighlight = lipgloss.Color("#F3F4F6") // Light gray
)

// Styles
var (
	StyleHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary).
			MarginBottom(1)

	StyleSubheader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF"))

	StyleSection = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorInfo).
			PaddingLeft(0)

	StyleMuted = lipgloss.NewStyle().
			Foreground(ColorMuted)

	StyleSuccess = lipgloss.NewStyle().
			Foreground(ColorSuccess)

	StyleWarning = lipgloss.NewStyle().
			Foreground(ColorWarning)

	StyleDanger = lipgloss.NewStyle().
			Foreground(ColorDanger)

	StyleBadge = lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1)

	StyleRiskLow = lipgloss.NewStyle().
			Foreground(ColorSuccess)

	StyleRiskMedium = lipgloss.NewStyle().
			Foreground(ColorWarning)

	StyleRiskHigh = lipgloss.NewStyle().
			Foreground(ColorDanger).
			Bold(true)

	StyleRiskCritical = lipgloss.NewStyle().
				Foreground(ColorDanger).
				Bold(true).
				Underline(true)

	StyleFileAdd = lipgloss.NewStyle().
			Foreground(ColorSuccess)

	StyleFileDel = lipgloss.NewStyle().
			Foreground(ColorDanger)

	StyleCommand = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#A78BFA")) // Light purple
)
