package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// col is a colour with fallbacks for 256- and 16-colour terminals.
func col(hex, ansi256, ansi string) lipgloss.TerminalColor {
	return lipgloss.CompleteColor{TrueColor: hex, ANSI256: ansi256, ANSI: ansi}
}

// Theme is a palette. The names come from docs/BRANDING.md's workshop:
// Plank is the darkest tone (text on coloured cells), Sawdust is body
// text, Grain is muted text, Rust the accent, Amber the playhead, Tape
// "playing", RedLight recording, Patina selection.
type Theme struct {
	Name, Desc                                                 string
	Plank, Sawdust, Grain, Rust, Amber, Tape, RedLight, Patina lipgloss.TerminalColor
	Tracks                                                     []lipgloss.TerminalColor
}

var themes = map[string]Theme{
	"workshop": {
		Name: "workshop", Desc: "warm wood and rust (default)",
		Plank: col("#2a2620", "235", "0"), Sawdust: col("#e8dcc4", "187", "7"), Grain: col("#8a7f6d", "101", "8"),
		Rust: col("#c8643b", "167", "1"), Amber: col("#f0b44c", "215", "3"), Tape: col("#8fbf6a", "107", "2"),
		RedLight: col("#e0453a", "167", "9"), Patina: col("#5f9e98", "72", "6"),
		Tracks: []lipgloss.TerminalColor{
			col("#c8643b", "167", "1"), col("#5f9e98", "72", "6"), col("#f0b44c", "215", "3"), col("#8fbf6a", "107", "2"),
			col("#a98bc4", "140", "5"), col("#d98aa0", "174", "13"), col("#7f9ccf", "110", "4"), col("#e8dcc4", "187", "7"),
		},
	},
	"night": {
		Name: "night", Desc: "cool blues for late sessions",
		Plank: col("#141a26", "234", "0"), Sawdust: col("#d6deeb", "189", "7"), Grain: col("#6b7894", "60", "8"),
		Rust: col("#82aaff", "111", "4"), Amber: col("#ffcb6b", "221", "3"), Tape: col("#7fdbca", "116", "6"),
		RedLight: col("#ff5874", "204", "9"), Patina: col("#c792ea", "177", "5"),
		Tracks: []lipgloss.TerminalColor{
			col("#82aaff", "111", "4"), col("#7fdbca", "116", "6"), col("#c792ea", "177", "5"), col("#addb67", "149", "2"),
			col("#f78c6c", "209", "1"), col("#ffcb6b", "221", "3"), col("#ff5874", "204", "9"), col("#d6deeb", "189", "7"),
		},
	},
	"paper": {
		Name: "paper", Desc: "dark ink for light terminals",
		Plank: col("#fbf7ef", "231", "15"), Sawdust: col("#2b2b2b", "235", "0"), Grain: col("#7a756c", "243", "8"),
		Rust: col("#b5401f", "130", "1"), Amber: col("#b07800", "136", "3"), Tape: col("#2f7d32", "28", "2"),
		RedLight: col("#c62828", "160", "9"), Patina: col("#1f6f8b", "24", "4"),
		Tracks: []lipgloss.TerminalColor{
			col("#b5401f", "130", "1"), col("#1f6f8b", "24", "4"), col("#b07800", "136", "3"), col("#2f7d32", "28", "2"),
			col("#7b3fa0", "91", "5"), col("#a83260", "125", "13"), col("#3b5aa8", "61", "12"), col("#4a4a4a", "238", "8"),
		},
	},
	"moss": {
		Name: "moss", Desc: "green phosphor, like an old scope",
		Plank: col("#0f1a0f", "233", "0"), Sawdust: col("#b8e0a0", "151", "10"), Grain: col("#5c7a4f", "65", "2"),
		Rust: col("#e0c060", "179", "3"), Amber: col("#f0e68c", "228", "11"), Tape: col("#7ccf5f", "113", "10"),
		RedLight: col("#e06c50", "167", "9"), Patina: col("#4fa38a", "72", "6"),
		Tracks: []lipgloss.TerminalColor{
			col("#7ccf5f", "113", "10"), col("#e0c060", "179", "3"), col("#4fa38a", "72", "6"), col("#b8e0a0", "151", "10"),
			col("#a0c878", "150", "2"), col("#d0b080", "180", "3"), col("#78b8a0", "109", "6"), col("#e0e8c0", "187", "7"),
		},
	},
}

var (
	cPlank, cSawdust, cGrain, cRust, cAmber, cTape, cRedLight, cPatina lipgloss.TerminalColor

	trackColors []lipgloss.TerminalColor

	sText, sMuted, sTitle, sAccent, sPlay, sRec, sHead, sHeadOnClip, sSel, sKey, sFocused, sBlurred, sSelArea, sLoop lipgloss.Style

	themeName string
)

func init() { SetTheme("workshop") }

// ThemeNames lists the themes, sorted.
func ThemeNames() []string {
	var out []string
	for n := range themes {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// SetTheme switches every colour and style. Views read the package styles
// each frame, so the next frame is drawn in the new theme.
func SetTheme(name string) error {
	t, ok := themes[strings.ToLower(name)]
	if !ok {
		return fmt.Errorf("unknown theme %q (have %s)", name, strings.Join(ThemeNames(), ", "))
	}
	themeName = t.Name
	cPlank, cSawdust, cGrain, cRust, cAmber, cTape, cRedLight, cPatina = t.Plank, t.Sawdust, t.Grain, t.Rust, t.Amber, t.Tape, t.RedLight, t.Patina
	trackColors = t.Tracks
	sText = lipgloss.NewStyle().Foreground(cSawdust)
	sMuted = lipgloss.NewStyle().Foreground(cGrain)
	sTitle = lipgloss.NewStyle().Foreground(cSawdust).Bold(true)
	sAccent = lipgloss.NewStyle().Foreground(cRust).Bold(true)
	sPlay = lipgloss.NewStyle().Foreground(cTape).Bold(true)
	sRec = lipgloss.NewStyle().Foreground(cRedLight).Bold(true)
	sHead = lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	sHeadOnClip = lipgloss.NewStyle().Background(cAmber).Foreground(cPlank)
	sSel = lipgloss.NewStyle().Background(cPatina).Foreground(cPlank)
	sKey = lipgloss.NewStyle().Foreground(cRust).Bold(true)
	sFocused = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cRust)
	sBlurred = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cGrain)
	sSelArea = lipgloss.NewStyle().Foreground(cPatina)
	sLoop = lipgloss.NewStyle().Foreground(cAmber).Underline(true)
	return nil
}
