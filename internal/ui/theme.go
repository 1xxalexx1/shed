package ui

import "github.com/charmbracelet/lipgloss"

// Palette from docs/BRANDING.md: truecolor with a 16-colour fallback.
func col(hex, ansi256, ansi string) lipgloss.TerminalColor {
	return lipgloss.CompleteColor{TrueColor: hex, ANSI256: ansi256, ANSI: ansi}
}

var (
	cPlank    = col("#2a2620", "235", "0")
	cSawdust  = col("#e8dcc4", "187", "7")
	cGrain    = col("#8a7f6d", "101", "8")
	cRust     = col("#c8643b", "167", "1")
	cAmber    = col("#f0b44c", "215", "3")
	cTape     = col("#8fbf6a", "107", "2")
	cRedLight = col("#e0453a", "167", "9")
	cPatina   = col("#5f9e98", "72", "6")

	trackColors = []lipgloss.TerminalColor{
		cRust, cPatina, cAmber, cTape,
		col("#a98bc4", "140", "5"), col("#d98aa0", "174", "13"),
		col("#7f9ccf", "110", "4"), cSawdust,
	}
)

var (
	sText       = lipgloss.NewStyle().Foreground(cSawdust)
	sMuted      = lipgloss.NewStyle().Foreground(cGrain)
	sTitle      = lipgloss.NewStyle().Foreground(cSawdust).Bold(true)
	sAccent     = lipgloss.NewStyle().Foreground(cRust).Bold(true)
	sPlay       = lipgloss.NewStyle().Foreground(cTape).Bold(true)
	sRec        = lipgloss.NewStyle().Foreground(cRedLight).Bold(true)
	sHead       = lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	sHeadOnClip = lipgloss.NewStyle().Background(cAmber).Foreground(cPlank)
	sSel        = lipgloss.NewStyle().Background(cPatina).Foreground(cPlank)
	sKey        = lipgloss.NewStyle().Foreground(cRust).Bold(true)
	sFocused    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cRust)
	sBlurred    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cGrain)
)
