package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	// Theme colors
	primaryColor   = lipgloss.Color("#7D56F4") // Purple
	secondaryColor = lipgloss.Color("#00D7AF") // Cyan/Teal
	accentColor    = lipgloss.Color("#FF79C6") // Pink
	orphanColor    = lipgloss.Color("#FF5555") // Red
	dirtyColor     = lipgloss.Color("#FFB86C") // Orange
	cleanColor     = lipgloss.Color("#50FA7B") // Green
	mutedColor     = lipgloss.Color("#6272A4") // Muted Blue/Gray
	bgDark         = lipgloss.Color("#21222C") // Dark Background
	bgHighlight    = lipgloss.Color("#282A36") // Card/Selected Background
	fgNormal       = lipgloss.Color("#F8F8F2") // Off-white text

	// Header Styles
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(primaryColor).
			Padding(0, 1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(mutedColor).
			PaddingLeft(1)

	statBadgeStyle = lipgloss.NewStyle().
			Background(bgDark).
			Foreground(fgNormal).
			Padding(0, 1).
			MarginRight(1)

	// Tab Styles
	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(secondaryColor).
			Padding(0, 1).
			MarginRight(1)

	inactiveTabStyle = lipgloss.NewStyle().
				Foreground(mutedColor).
				Background(bgDark).
				Padding(0, 1).
				MarginRight(1)

	// Table Styles
	normalRowStyle = lipgloss.NewStyle().
			Foreground(fgNormal)

	// Modal / Card Styles
	modalBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(primaryColor).
			Padding(1, 2).
			Background(bgHighlight)

	warningBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(orphanColor).
			Padding(1, 2).
			Background(bgDark)

	// Help / Footer Styles
	helpKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor)

	helpDescStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	statusMsgStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(secondaryColor).
			Padding(0, 1)

	errorMsgStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(orphanColor).
			Padding(0, 1)
)
