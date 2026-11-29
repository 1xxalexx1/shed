package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type helpSection struct {
	title string
	keys  [][2]string
}

var helpGlobal = helpSection{"Anywhere", [][2]string{
	{"space", "play / stop"}, {"0", "back to start"}, {"g", "play from cursor"}, {"T", "tap tempo"},
	{"o", "loop on/off"}, {"tab", "switch pane"}, {"esc", "back / close"},
	{"i", "musical typing (esc stops)"}, {"R", "record (count-in, then play)"},
	{"C", "metronome click"}, {"ctrl+z / ctrl+y", "undo / redo"},
	{"mouse", "click, double-click clips, drag sliders"}, {"ctrl+s", "save"}, {":", "command line"}, {"ctrl+p or F1", "all actions, searchable"}, {"?", "this help"}, {"q", "quit"},
}}

var helpArrange = helpSection{"Tracks", [][2]string{
	{"j / k", "select track"}, {"h / l", "move cursor"}, {"b / w", "back / forward a bar"},
	{"J / K", "move track down / up"}, {"H / L", "move whole track in time"},
	{"alt+h / alt+l", "move clip in time"}, {"alt+j / alt+k", "move clip to track below / above"}, {"} / {", "same, without alt"},
	{"- / =", "zoom"}, {"m / s", "mute / solo"}, {"enter or e", "edit clip"},
	{"N", "new track"}, {"n", "new clip"}, {"d", "duplicate clip"}, {"x", "delete clip"},
	{"t", "split clip"}, {", / .", "shorter / longer"}, {"< / >", "move clip (no alt)"},
	{"u", "make clip unique"}, {"y / p", "copy / paste clip at cursor"}, {"[ / ]", "loop start / end"},
	{"A", "automation lane: volume, pan"}, {"M", "mixer"}, {"I", "instrument"},
	{"( / )", "previous / next marker"}, {":mark NAME | rm", "marker at the cursor"},
	{":clip PATTERN", "place an existing pattern"},
}}

var helpRoll = helpSection{"Piano roll", [][2]string{
	{"h j k l", "move cursor"}, {"pgup / pgdn", "octave"}, {"enter", "add / remove note"},
	{"x", "delete note"}, {", / .", "shorter / longer"}, {"[ / ]", "velocity"},
	{"H J K L", "move note (or the selection)"}, {"- / =", "grid size"},
	{"v", "select a box (esc ends)"}, {"ctrl+a", "select all"}, {"y / p", "copy / paste at cursor"},
	{":transpose N", "selection or whole pattern"}, {":snap [%]", "quantize notes to the grid"},
	{":humanize [%]", "nudge timing and velocity"},
}}

var helpDrums = helpSection{"Drum grid", [][2]string{
	{"h j k l", "move cursor"}, {"enter", "toggle step"}, {"x", "clear step"},
	{"[ / ]", "velocity"}, {"{ / }", "swing"}, {", / .", "fewer / more steps"},
	{"M", "mute row"}, {"y / p", "copy / paste row"}, {"c", "clear row"},
}}

var helpMixer = helpSection{"Mixer", [][2]string{
	{"h / l", "strip"}, {"j / k", "row"}, {"[ / ]", "adjust"}, {"{ / }", "adjust more"},
	{"enter", "add / edit effect"}, {"x", "remove effect"}, {"m / s", "mute / solo"},
	{"(effect) h / l", "adjust param"}, {"(effect) H / L", "adjust x10"}, {"(effect) 0", "reset param"},
}}

var helpInst = helpSection{"Instrument", [][2]string{
	{"j / k", "param"}, {"h / l", "adjust"}, {"H / L", "adjust x10"},
	{"p", "presets"}, {"a", "audition"},
}}

var helpTyping = helpSection{"Musical typing (i)", [][2]string{
	{"a w s e d f t g y h u j k", "one octave, C to C"},
	{"o l p ;", "up to E"}, {"z / x", "octave down / up"}, {"c / v", "velocity"},
	{"(drums) a s d f g h j", "kick snare clap hat ohat toms"}, {"esc", "stop typing"},
}}

var helpCommands = helpSection{"Commands", [][2]string{
	{":w [name]", "save (as)"}, {":q  :q!  :wq", "quit"}, {":bpm 96", "tempo"},
	{":loop 1 5", "loop bars 1 to 5"}, {":sig 3  :key A min", "meter, key"}, {":name TITLE", "rename song"}, {":theme NAME", "colours (saved)"}, {":export [file.wav]", "render to WAV"}, {":export stems [dir]", "one WAV per track"}, {":export loop", "just the loop region"}, {":export midi  :import F.mid", "MIDI files"},
	{":track add KIND [name]", "pluck pad fm wave drums sampler audio"}, {":track rm | rename NAME", ""},
	{":inst pluck|pad|fm|wave", "swap instrument"}, {":sample FILE.wav", "sampler: load; audio track: place"},
	{":undo  :redo", ""}, {":tutorial", "guided tour"}, {":recover", "load a newer autosave"},
	{":midi", "show MIDI inputs"}, {":metro on|off", ""}, {":countin 0-4", "bars before recording"}, {":quantize 1/16|off", "record quantize"},
}}

func (m Model) helpSections() []helpSection {
	var ctx helpSection
	switch {
	case m.focus == focusEditor && m.edKind == edRoll:
		ctx = helpRoll
	case m.focus == focusEditor && m.edKind == edDrums:
		ctx = helpDrums
	case m.focus == focusEditor && m.edKind == edMixer:
		ctx = helpMixer
	case m.focus == focusEditor && m.edKind == edInst:
		ctx = helpInst
	default:
		ctx = helpArrange
	}
	return []helpSection{ctx, helpGlobal, helpTyping, helpCommands}
}

func renderSection(s helpSection, w int) []string {
	lines := []string{sAccent.Render(s.title)}
	kw := 0
	for _, k := range s.keys {
		kw = max(kw, lipgloss.Width(k[0]))
	}
	kw = min(kw, w/2)
	for _, k := range s.keys {
		lines = append(lines, ansi.Truncate(sKey.Render(pad(k[0], kw))+"  "+sText.Render(k[1]), w, ""))
	}
	return append(lines, "")
}

// helpView fills w×h with the help for the focused pane, in two columns.
func (m Model) helpView(w, h int) string {
	body := m.helpBody(w)
	rows := h - 2
	scroll := min(m.helpScroll, max(0, len(body)-rows))
	hint := " — keys for the focused pane first. ? or esc closes."
	if len(body) > rows {
		hint += " j/k scroll"
		if scroll+rows < len(body) {
			hint += " (more below)"
		}
	}
	lines := []string{pad(sTitle.Render("Help")+sMuted.Render(hint), w), strings.Repeat(" ", w)}
	lines = append(lines, body[scroll:min(len(body), scroll+rows)]...)
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	for i := range lines {
		if lipgloss.Width(lines[i]) > w {
			lines[i] = ansi.Truncate(lines[i], w, "")
		}
	}
	return strings.Join(lines[:h], "\n")
}

// helpBody is the two-column help, one string per line, w wide.
func (m Model) helpBody(w int) []string {
	colW := (w - 3) / 2
	var left, right []string
	// The focused pane's keys go top left; the rest fill whichever column
	// is shorter.
	for i, s := range m.helpSections() {
		r := renderSection(s, colW)
		if i == 0 || (i > 1 && len(left) <= len(right)) {
			left = append(left, r...)
		} else {
			right = append(right, r...)
		}
	}
	var body []string
	for i := 0; i < max(len(left), len(right)); i++ {
		var a, b string
		if i < len(left) {
			a = left[i]
		}
		if i < len(right) {
			b = right[i]
		}
		body = append(body, pad(" "+pad(a, colW)+" "+b, w))
	}
	return body
}

// helpMaxScroll is how far the help can scroll at the current size.
func (m Model) helpMaxScroll() int {
	return max(0, len(m.helpBody(m.w-2))-(m.h-3-2-2))
}
