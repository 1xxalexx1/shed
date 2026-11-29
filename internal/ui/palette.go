package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// action is one entry in the action palette (ctrl+p). It runs either by
// replaying keys (in the pane it belongs to) or through the command line:
// a cmd ending in a space opens the prompt for the user to finish it.
type action struct {
	group, name string
	keys        string   // shown as the shortcut
	press       []string // keys to replay
	cmd         string
	on          edKind // editor the action belongs to; edNone means the tracks pane or anywhere
	tracks      bool   // needs the tracks pane focused
	tags        string // extra search words
}

var actions = []action{
	{group: "Play", name: "Add a marker at the cursor…", keys: ":mark NAME", cmd: "mark ", tags: "section label verse drop"},
	{group: "Play", name: "Next / previous marker", keys: ") (", tags: "jump section"},
	{group: "Play", name: "Remove the marker at the cursor", keys: ":mark rm", cmd: "mark rm", tags: "section delete"},
	{group: "Play", name: "Play / stop", keys: "space", press: []string{" "}},
	{group: "Play", name: "Back to start", keys: "0", press: []string{"0"}},
	{group: "Play", name: "Play from cursor", keys: "g", press: []string{"g"}},
	{group: "Play", name: "Loop on / off", keys: "o", press: []string{"o"}},
	{group: "Play", name: "Set loop to bars…", keys: ":loop 1 5", cmd: "loop "},
	{group: "Play", name: "Set loop start at cursor", keys: "[", press: []string{"["}, tracks: true},
	{group: "Play", name: "Set loop end at cursor", keys: "]", press: []string{"]"}, tracks: true},
	{group: "Play", name: "Tempo…", keys: ":bpm 120", cmd: "bpm "},
	{group: "Play", name: "Tap tempo", keys: "T", press: []string{"T"}, tags: "bpm speed beat"},
	{group: "Play", name: "Time signature…", keys: ":sig 3", cmd: "sig ", tags: "meter waltz 3/4 beats per bar"},
	{group: "File", name: "Song key…", keys: ":key A min", cmd: "key ", tags: "scale"},
	{group: "File", name: "Theme / colours…", keys: ":theme night", cmd: "theme ", tags: "color colour dark light palette"},
	{group: "File", name: "Rename song…", keys: ":name", cmd: "name ", tags: "title"},
	{group: "Play", name: "Musical typing (play with the keyboard)", keys: "i", press: []string{"i"}, tags: "piano notes qwerty"},

	{group: "Record", name: "Record into selected track", keys: "R", press: []string{"R"}, tags: "microphone mic take overdub"},
	{group: "Record", name: "Metronome on / off", keys: "C", press: []string{"C"}},
	{group: "Record", name: "Count-in bars…", keys: ":countin 1", cmd: "countin "},
	{group: "Record", name: "Record quantize…", keys: ":quantize 1/16", cmd: "quantize "},
	{group: "Record", name: "Show MIDI inputs", keys: ":midi", cmd: "midi"},

	{group: "Track", name: "New track…", keys: "N", press: []string{"N"}, tracks: true, tags: "add instrument synth drums sampler audio"},
	{group: "Track", name: "Instrument panel (sound, presets)", keys: "I", press: []string{"I"}, tracks: true, tags: "synth sound patch filter envelope lfo wavetable"},
	{group: "Track", name: "Mixer and effects", keys: "M", press: []string{"M"}, tracks: true, tags: "effects fx reverb delay eq compressor chorus distortion volume pan send master"},
	{group: "Track", name: "Change instrument…", keys: ":inst wave", cmd: "inst ", tags: "synth pluck pad fm wave swap"},
	{group: "Track", name: "Load a WAV (sampler / audio track)…", keys: ":sample", cmd: "sample ", tags: "import audio file"},
	{group: "Track", name: "Rename track…", keys: ":track rename", cmd: "track rename "},
	{group: "Track", name: "Delete track", keys: ":track rm", cmd: "track rm"},
	{group: "Track", name: "Automation (volume / pan over time)", keys: "A", press: []string{"A"}, tracks: true, tags: "fade envelope curve ramp swell"},
	{group: "Track", name: "Mute", keys: "m", press: []string{"m"}, tracks: true},
	{group: "Track", name: "Solo", keys: "s", press: []string{"s"}, tracks: true},
	{group: "Track", name: "Move track up", keys: "K", press: []string{"K"}, tracks: true},
	{group: "Track", name: "Move track down", keys: "J", press: []string{"J"}, tracks: true},
	{group: "Track", name: "Shift whole track earlier", keys: "H", press: []string{"H"}, tracks: true},
	{group: "Track", name: "Shift whole track later", keys: "L", press: []string{"L"}, tracks: true},

	{group: "Clip", name: "Place an existing pattern…", keys: ":clip NAME", cmd: "clip ", tags: "reuse pattern insert linked"},
	{group: "Clip", name: "Edit clip (piano roll / drums)", keys: "enter", press: []string{"enter"}, tracks: true},
	{group: "Clip", name: "New clip", keys: "n", press: []string{"n"}, tracks: true},
	{group: "Clip", name: "Duplicate clip", keys: "d", press: []string{"d"}, tracks: true},
	{group: "Clip", name: "Delete clip", keys: "x", press: []string{"x"}, tracks: true},
	{group: "Clip", name: "Split clip at cursor", keys: "t", press: []string{"t"}, tracks: true},
	{group: "Clip", name: "Make clip shorter", keys: ",", press: []string{","}, tracks: true},
	{group: "Clip", name: "Make clip longer", keys: ".", press: []string{"."}, tracks: true},
	{group: "Clip", name: "Move clip earlier", keys: "alt+h", press: []string{"<"}, tracks: true},
	{group: "Clip", name: "Move clip later", keys: "alt+l", press: []string{">"}, tracks: true},
	{group: "Clip", name: "Move clip to track above", keys: "alt+k", press: []string{"alt+k"}, tracks: true},
	{group: "Clip", name: "Move clip to track below", keys: "alt+j", press: []string{"alt+j"}, tracks: true},
	{group: "Clip", name: "Make clip unique (own copy)", keys: "u", press: []string{"u"}, tracks: true},
	{group: "Clip", name: "Copy clip", keys: "y", press: []string{"y"}, tracks: true},
	{group: "Clip", name: "Paste clip at cursor", keys: "p", press: []string{"p"}, tracks: true},
	{group: "Clip", name: "Zoom in", keys: "=", press: []string{"="}, tracks: true},
	{group: "Clip", name: "Zoom out", keys: "-", press: []string{"-"}, tracks: true},

	{group: "Piano roll", name: "Add / remove note", keys: "enter", press: []string{"enter"}, on: edRoll},
	{group: "Piano roll", name: "Delete note", keys: "x", press: []string{"x"}, on: edRoll},
	{group: "Piano roll", name: "Note shorter / longer", keys: ", .", on: edRoll},
	{group: "Piano roll", name: "Velocity down / up", keys: "[ ]", on: edRoll},
	{group: "Piano roll", name: "Move note", keys: "H J K L", on: edRoll},
	{group: "Piano roll", name: "Finer grid", keys: "=", press: []string{"="}, on: edRoll},
	{group: "Piano roll", name: "Coarser grid", keys: "-", press: []string{"-"}, on: edRoll},
	{group: "Piano roll", name: "Octave up / down", keys: "pgup pgdn", on: edRoll},
	{group: "Piano roll", name: "Select a box of notes", keys: "v", press: []string{"v"}, on: edRoll, tags: "selection marquee"},
	{group: "Piano roll", name: "Select all notes", keys: "ctrl+a", press: []string{"ctrl+a"}, on: edRoll},
	{group: "Piano roll", name: "Copy notes", keys: "y", press: []string{"y"}, on: edRoll, tags: "yank"},
	{group: "Piano roll", name: "Paste notes at cursor", keys: "p", press: []string{"p"}, on: edRoll},
	{group: "Piano roll", name: "Transpose…", keys: ":transpose 12", cmd: "transpose ", on: edRoll, tags: "pitch octave semitone"},
	{group: "Piano roll", name: "Snap notes to the grid", keys: ":snap", cmd: "snap", on: edRoll, tags: "quantize timing tighten"},
	{group: "Piano roll", name: "Humanize notes", keys: ":humanize", cmd: "humanize", on: edRoll, tags: "random loose groove velocity"},

	{group: "Drums", name: "Toggle step", keys: "enter", press: []string{"enter"}, on: edDrums},
	{group: "Drums", name: "Mute row", keys: "M", press: []string{"M"}, on: edDrums},
	{group: "Drums", name: "Copy row", keys: "y", press: []string{"y"}, on: edDrums, tags: "yank pattern hits"},
	{group: "Drums", name: "Paste row", keys: "p", press: []string{"p"}, on: edDrums},
	{group: "Drums", name: "Clear row", keys: "c", press: []string{"c"}, on: edDrums, tags: "erase empty"},
	{group: "Drums", name: "Velocity down / up", keys: "[ ]", on: edDrums},
	{group: "Drums", name: "Swing less / more", keys: "{ }", on: edDrums},
	{group: "Drums", name: "Fewer steps", keys: ",", press: []string{","}, on: edDrums},
	{group: "Drums", name: "More steps", keys: ".", press: []string{"."}, on: edDrums},

	{group: "Instrument", name: "Browse presets", keys: "p", press: []string{"p"}, on: edInst, tags: "sound patch"},
	{group: "Instrument", name: "Audition (play a note)", keys: "a", press: []string{"a"}, on: edInst},

	{group: "Mixer", name: "Add / edit effect", keys: "enter", press: []string{"enter"}, on: edMixer},
	{group: "Mixer", name: "Remove effect", keys: "x", press: []string{"x"}, on: edMixer},

	{group: "File", name: "Save", keys: "ctrl+s", press: []string{"ctrl+s"}},
	{group: "File", name: "Save as…", keys: ":w name", cmd: "w "},
	{group: "File", name: "Export song to WAV", keys: ":export", cmd: "export", tags: "render bounce mixdown"},
	{group: "File", name: "Export stems (one WAV per track)", keys: ":export stems", cmd: "export stems"},
	{group: "File", name: "Export the loop region to WAV", keys: ":export loop", cmd: "export loop", tags: "render bounce sample"},
	{group: "File", name: "Export MIDI file", keys: ":export midi", cmd: "export midi", tags: "mid smf daw"},
	{group: "File", name: "Import a MIDI file…", keys: ":import song.mid", cmd: "import ", tags: "mid smf open load"},
	{group: "File", name: "Undo", keys: "ctrl+z", press: []string{"ctrl+z"}},
	{group: "File", name: "Redo", keys: "ctrl+y", press: []string{"ctrl+y"}},
	{group: "File", name: "Recover autosave", keys: ":recover", cmd: "recover"},
	{group: "File", name: "Help: every key", keys: "?", press: []string{"?"}},
	{group: "File", name: "Tutorial: a guided first song", keys: ":tutorial", cmd: "tutorial", tags: "tour learn start beginner guide"},
	{group: "File", name: "Quit", keys: "q", press: []string{"q"}},
}

type palette struct {
	on     bool
	filter string
	i      int // selected row in the filtered list
}

// paletteItems lists what fits the current context: the focused editor's
// own actions first, then everything else.
func (m Model) paletteItems() []action {
	var ed edKind = edNone
	if m.focus == focusEditor {
		ed = m.edKind
	}
	// The focused editor's actions first, then the general ones, then the
	// other editors' (running one of those says how to open its editor).
	var own, rest, other []action
	for _, a := range actions {
		switch {
		case a.on != edNone && a.on == ed:
			own = append(own, a)
		case a.on == edNone:
			rest = append(rest, a)
		default:
			other = append(other, a)
		}
	}
	all := append(append(own, rest...), other...)
	f := strings.ToLower(strings.TrimSpace(m.pal.filter))
	if f == "" {
		return all
	}
	// Every word must appear somewhere; names that contain the whole
	// filter come first.
	var best, ok []action
	for _, a := range all {
		hay := strings.ToLower(a.group + " " + a.name + " " + a.keys + " " + a.tags)
		match := true
		for _, w := range strings.Fields(f) {
			if !strings.Contains(hay, w) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if strings.Contains(strings.ToLower(a.name), f) {
			best = append(best, a)
		} else {
			ok = append(ok, a)
		}
	}
	return append(best, ok...)
}

func (m Model) openPalette() Model {
	m.pal = palette{on: true}
	return m
}

func (m Model) paletteKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := m.paletteItems()
	switch k.String() {
	case "esc", "ctrl+c", "ctrl+p", "f1":
		m.pal.on = false
		return m, nil
	case "up", "ctrl+k", "shift+tab":
		m.pal.i = max(0, m.pal.i-1)
		return m, nil
	case "down", "ctrl+j", "ctrl+n", "tab":
		m.pal.i = max(0, min(len(items)-1, m.pal.i+1))
		return m, nil
	case "enter":
		m.pal.on = false
		if m.pal.i >= 0 && m.pal.i < len(items) {
			return m.runAction(items[m.pal.i])
		}
		return m, nil
	case "backspace":
		if r := []rune(m.pal.filter); len(r) > 0 {
			m.pal.filter = string(r[:len(r)-1])
		}
	case " ":
		m.pal.filter += " "
	default:
		if k.Type == tea.KeyRunes && !k.Alt {
			m.pal.filter += string(k.Runes)
		}
	}
	m.pal.i = 0
	return m, nil
}

func (m Model) runAction(a action) (tea.Model, tea.Cmd) {
	if a.cmd != "" {
		if strings.HasSuffix(a.cmd, " ") {
			m.cmdOn, m.cmdBuf = true, a.cmd
			m.status = "Finish the command, then press enter (tab completes)."
			return m, nil
		}
		return m.runCommand(a.cmd)
	}
	if len(a.press) == 0 {
		m.status = "That's more than one key: press " + a.keys + " yourself."
		return m, nil
	}
	if a.on != edNone && (m.focus != focusEditor || m.edKind != a.on) {
		m.status = "That's a " + strings.ToLower(a.group) + " key. " + openHint[a.on]
		return m, nil
	}
	if a.tracks {
		m.focus = focusArrange
	}
	var model tea.Model = m
	var cmds []tea.Cmd
	for _, k := range a.press {
		var c tea.Cmd
		mm := model.(Model)
		switch k {
		case "ctrl+z":
			mm.undo()
			model = mm
			continue
		case "ctrl+y":
			mm.redo()
			model = mm
			continue
		}
		model, c = mm.handleKey(keyMsg(k))
		cmds = append(cmds, c)
	}
	return model, tea.Batch(cmds...)
}

// keyMsg turns a key name as written in the tables back into a key event.
func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+a":
		return tea.KeyMsg{Type: tea.KeyCtrlA}
	}
	if r, ok := strings.CutPrefix(k, "alt+"); ok {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r), Alt: true}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func (m Model) paletteView(w, h int) string {
	items := m.paletteItems()
	title := sTitle.Render("Actions") + sMuted.Render(" — type to search, ↑/↓ choose, enter runs, esc closes. The key on the right does it directly.")
	prompt := " " + sKey.Render("›") + " " + sText.Render(tail(m.pal.filter, w-6)) + sAccent.Render("▏")
	lines := []string{pad(ansi.Truncate(title, w, ""), w), pad(prompt, w), strings.Repeat(" ", w)}
	rows := h - len(lines)
	top := max(0, m.pal.i-rows+1)
	if len(items) == 0 {
		lines = append(lines, pad(sMuted.Render("   nothing matches"), w))
	}
	kw := 16
	for i := top; i < len(items) && len(lines) < h; i++ {
		a := items[i]
		grp := sMuted.Render(pad(a.group, 11))
		name := a.name
		row := "   " + grp + " " + sText.Render(name)
		keys := sKey.Render(a.keys)
		gap := w - lipgloss.Width(row) - kw - 2
		line := row + strings.Repeat(" ", max(1, gap)) + pad(keys, kw)
		if i == m.pal.i {
			line = " " + sAccent.Render("▶") + " " + grp + " " + sSel.Render(name) + strings.Repeat(" ", max(1, gap)) + pad(keys, kw)
		}
		lines = append(lines, pad(ansi.Truncate(line, w, ""), w))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

// tail keeps the end of s within w cells, so the cursor stays in view.
func tail(s string, w int) string {
	r := []rune(s)
	if w < 2 || len(r) <= w {
		return s
	}
	return "…" + string(r[len(r)-(w-1):])
}

// openHint says how to get to each editor.
var openHint = map[edKind]string{
	edRoll:  "Open a melodic clip first: select it and press enter.",
	edDrums: "Open a drum clip first: select it on the Drums track and press enter.",
	edInst:  "Open the instrument panel first: I.",
	edMixer: "Open the mixer first: M.",
}
