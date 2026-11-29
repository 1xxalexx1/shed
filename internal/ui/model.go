// Package ui is the Bubble Tea terminal interface.
package ui

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/1xxalexx1/shed/internal/config"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

const (
	minW, minH = 100, 30
	frameRate  = time.Second / 30
	listW      = 22 // track list column width, excluding the divider
)

type focus int

const (
	focusArrange focus = iota
	focusEditor
)

type edKind int

const (
	edNone edKind = iota
	edRoll
	edDrums
	edMixer
	edInst
	edTrackPick
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(frameRate, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Model is the top-level UI state.
type Model struct {
	proj *project.Project
	dir  string
	eng  *engine.Engine
	song *engine.Song // the song the engine currently plays (UI-side handle)

	w, h    int
	sel     int // selected track
	scroll  int64
	zoom    int64 // ticks per timeline cell
	meters  []float32
	master  float32
	status  string
	dirty   bool
	playing bool
	pos     int64 // frames
	focus   focus
	acur    int64 // arrange cursor, ticks
	edKind  edKind
	roll    roll
	drum    drumGrid
	mix     mixer
	ip      instPanel
	tp      trackPick
	typing  bool
	help    bool
	octave  int
	typeVel int
	hist    history
	// fxKinds records the effect types last sent to each live chain
	// (keyed by *engine.Track, or masterKey), so the UI never reads engine
	// state to decide whether a chain must be rebuilt.
	fxKinds map[any][]string
	timing  seq.Timing // UI copy; the engine's copy is changed by command

	cmdOn      bool
	rec        recState
	midi       midiState
	recorder   RecorderFunc
	counting   bool  // count-in running (from the engine)
	countLeft  int64 // count-in frames left
	comp       completion
	pal        palette
	cfg        config.Config
	cfgPath    string
	helpScroll int
	tut        tutorial
	lane       laneState
	load       float32    // DSP load, smoothed
	noteClip   []seq.Note // piano-roll clipboard, ticks from the first note
	rowClip    []seq.Note // drum-grid row clipboard
	rowClipOK  bool
	rng        *rand.Rand // :humanize; nil means seeded from the clock
	taps       []time.Time
	mergeUndo  bool             // this key continues the last undo step (tap tempo)
	holds      map[int]*keyHold // typed notes still sounding
	drumPress  map[int]time.Time
	clock      func() time.Time // tests replace it; nil is time.Now
	clipBoard  *project.Clip    // tracks-pane clipboard
	clipKind   string           // kindOf the track it came from
	later      tea.Cmd          // a command an editor key wants run (auditions)
	click      lastClick
	cmdBuf     string
	quitArmed  bool
	exporting  bool
}

// New builds the UI for a loaded project and a running engine playing song.
func New(p *project.Project, dir string, eng *engine.Engine, song *engine.Song) Model {
	kinds := map[any][]string{masterKey: kindsOf(p.MasterEffects)}
	for i, t := range song.Tracks {
		if i < len(p.Tracks) {
			kinds[t] = kindsOf(p.Tracks[i].Effects)
		}
	}
	return Model{
		fxKinds: kinds,
		proj:    p, dir: dir, eng: eng, song: song, timing: song.Timing,
		zoom: seq.PPQ, octave: 4, typeVel: 100, rec: defaultRec(),
		meters: make([]float32, len(p.Tracks)),
		status: "Press space to play.",
	}
}

// Unsaved marks the project as not yet written to disk.
func (m Model) Unsaved() Model { m.dirty = true; return m }

// WithStatus sets the initial status-bar message.
func (m Model) WithStatus(s string) Model { m.status = s; return m }

func (m Model) Init() tea.Cmd { return tea.Batch(tick(), autosaveTick(), m.waitMIDI()) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		m.playing = m.eng.Playing()
		m.pos = m.eng.Position()
		m.countLeft = m.eng.CountIn()
		if m.rec.audio != nil {
			m.rec.level = max(m.rec.audio.Level(), m.rec.level*0.8)
		}
		m.counting = m.countLeft > 0
		if m.rec.on && (m.playing || m.counting) {
			m.rec.running = true
		} else if m.rec.on && m.rec.running {
			m.stopRecord() // transport stopped some other way
		}
		for i, t := range m.song.Tracks {
			if i < len(m.meters) {
				m.meters[i] = max(t.TakePeak(), m.meters[i]*0.8)
			}
		}
		m.master = max(m.eng.TakeMasterPeak(), m.master*0.8)
		m.load = max(m.eng.TakeLoad(), m.load*0.9)
		m.follow()
		return m, tick()
	case midiMsg:
		return m.onMIDI(msg), m.waitMIDI()
	case autosaveMsg:
		m.autosave()
		return m, autosaveTick()
	case holdCheckMsg:
		return m, m.holdChecked(msg)
	case noteOffMsg:
		tr, pitch := msg.tr, msg.pitch
		m.send(func(*engine.Engine) { tr.Inst.NoteOff(pitch) })
		return m, nil
	case exportDoneMsg:
		m.exporting = false
		if msg.err != nil {
			m.status = "Couldn't export: " + msg.err.Error()
		} else if msg.stems > 0 {
			m.status = fmt.Sprintf("Exported %d stems to %s.", msg.stems, m.shortPath(msg.path))
		} else {
			m.status = fmt.Sprintf("Exported %s (%.1f s).", m.shortPath(msg.path), msg.secs)
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionMotion {
			return m.mouse(msg), nil // drags belong to the press's undo step
		}
		before := m.proj.Clone()
		mm := m.mouse(msg)
		if !mm.rec.on && !reflect.DeepEqual(before, mm.proj) && mm.proj == m.proj {
			mm.hist.push(before)
		}
		mm.tutCheck()
		c := mm.later
		mm.later = nil
		return mm, c
	case tea.KeyMsg:
		// Fast typing and pastes arrive as one multi-rune key; replay them
		// one key at a time so every rune gets normal handling.
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Alt {
			var cmds []tea.Cmd
			var model tea.Model = m
			for _, r := range msg.Runes {
				k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
				if r == ' ' {
					k = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
				}
				var c tea.Cmd
				model, c = model.Update(k)
				cmds = append(cmds, c)
			}
			return model, tea.Batch(cmds...)
		}
		if !m.cmdOn {
			switch msg.String() {
			case "ctrl+z":
				m.undo()
				return m, nil
			case "ctrl+y":
				m.redo()
				return m, nil
			}
		}
		before := m.proj.Clone()
		if !m.cmdOn && !m.pal.on {
			m.status = "" // a message belongs to the key that made it
		}
		m.mergeUndo = false
		nm, cmd := m.handleKey(msg)
		mm := nm.(Model)
		if !mm.rec.on && !m.rec.on && !mm.mergeUndo && !reflect.DeepEqual(before, mm.proj) && mm.proj == m.proj {
			mm.hist.push(before)
		}
		mm.tutCheck()
		return mm, cmd
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.cmdOn {
		return m.cmdKey(msg)
	}
	if m.pal.on {
		return m.paletteKey(msg)
	}
	if msg.String() == "ctrl+p" || msg.String() == "f1" {
		m.help = false
		return m.openPalette(), nil
	}
	armed := m.quitArmed
	m.quitArmed = false
	if msg.String() == "q" {
		if m.rec.on {
			m.stopRecord()
			m.quitArmed = true
			m.status = "Stopped recording. Press q again to quit (unsaved), or ctrl+s to save."
			return m, nil
		}
		if m.dirty && !armed {
			m.quitArmed = true
			m.status = "Unsaved changes. Press q again to quit, or ctrl+s to save."
			return m, nil
		}
		return m.quit()
	}
	return m.key(msg)
}

func (m *Model) edTrack() int {
	if m.edKind == edMixer || m.edKind == edTrackPick {
		return -1
	}
	if m.edKind == edInst {
		return m.ip.track
	}
	if m.edKind == edDrums {
		return m.drum.track
	}
	return m.roll.track
}

func (m *Model) editorKey(k string) bool {
	switch m.edKind {
	case edDrums:
		return m.drumKey(k)
	case edMixer:
		return m.mixKey(k)
	case edTrackPick:
		return m.trackPickKey(k)
	}
	return m.rollKey(k)
}

func (m *Model) editorView(w, h int) string {
	var v string
	switch m.edKind {
	case edDrums:
		v = m.drumView(w, h)
	case edMixer:
		v = m.mixView(w, h)
	case edInst:
		v = m.instView(w, h)
	case edTrackPick:
		v = m.trackPickView(w, h)
	default:
		v = m.rollView(w, h)
	}
	// A line wider than the pane would wrap and push the layout down.
	lines := strings.Split(v, "\n")
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			lines[i] = ansi.Truncate(l, w, "…")
		}
	}
	return strings.Join(lines, "\n")
}

// headTick is the playhead in ticks.
func (m Model) headTick() int64 { return m.timing.FrameToTick(m.pos) }

func (m *Model) send(c engine.Command) {
	if !m.eng.Send(c) {
		m.status = "Audio engine is busy. Try again."
	}
}

func (m Model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if !m.cmdOn && !m.pal.on {
		k = macOption(k)
	}
	ks := k.String()
	if m.help {
		switch ks {
		case "?", "esc", "q":
			m.help = false
		case "j", "down":
			m.helpScroll++
		case "k", "up":
			m.helpScroll = max(0, m.helpScroll-1)
		case "pgdown", " ", "ctrl+d":
			m.helpScroll += 10
		case "pgup", "ctrl+u":
			m.helpScroll = max(0, m.helpScroll-10)
		}
		m.helpScroll = min(m.helpScroll, m.helpMaxScroll())
		return m, nil
	}
	if ks == "?" {
		m.help, m.helpScroll = true, 0
		return m, nil
	}
	if m.typing {
		if cmd, ok := m.typingKey(ks); ok {
			return m, cmd
		}
	}
	if ks == "i" {
		m.typing = true
		m.status = "Musical typing on: a-; play, z/x octave, c/v velocity, esc stops."
		return m, nil
	}
	switch ks {
	case "tab":
		if m.focus == focusEditor {
			m.focus = focusArrange
		} else if m.edKind != edNone && m.edTrack() == m.sel {
			m.focus = focusEditor
		} else {
			m.openEditor()
		}
		return m, nil
	case "e":
		if m.focus == focusArrange {
			m.openEditor()
			return m, nil
		}
	case "M":
		if m.focus == focusArrange {
			m.openMixer()
			return m, nil
		}
	case "I":
		// No editor uses I, so it opens the panel from anywhere.
		m.openInstPanel()
		return m, nil
	case "N":
		if m.focus == focusArrange {
			m.openTrackPick()
			return m, nil
		}
	case "esc":
		if m.focus == focusArrange && m.lane.on {
			m.lane.on = false
			m.status = "Automation lane closed."
			return m, nil
		}
		if m.focus == focusEditor && m.edKind == edRoll && m.roll.sel.on {
			m.roll.sel = rollSel{}
			m.status = "Selection off."
			return m, nil
		}
		if m.focus == focusEditor && m.edKind == edMixer && m.mix.mode != mixStrips {
			m.mix.mode = mixStrips
			return m, nil
		}
		if m.edKind == edTrackPick {
			m.edKind, m.focus = edNone, focusArrange
		} else if m.focus == focusEditor {
			m.focus = focusArrange
		} else {
			m.edKind = edNone
		}
		return m, nil
	}
	if m.focus == focusEditor && m.edKind == edInst {
		if cmd, ok := m.instKey(ks); ok {
			return m, cmd
		}
	}
	if m.focus == focusEditor && m.editorKey(ks) {
		c := m.later
		m.later = nil
		return m, c
	}
	if m.focus == focusArrange && m.arrangeKey(ks) {
		return m, nil
	}
	switch ks {
	case "ctrl+c":
		return m.quit()
	case ":":
		m.cmdOn, m.cmdBuf = true, ""
		return m, nil
	case "R":
		m.toggleRecord()
		return m, nil
	case "C":
		m.setMetro(!m.rec.metro)
		return m, nil
	case " ":
		if m.counting {
			m.send(func(e *engine.Engine) { e.Stop() })
			m.counting, m.playing = false, false
			m.stopRecord()
			return m, nil
		}
		if m.playing {
			m.stopRecord()
			m.send(func(e *engine.Engine) { e.Stop() })
		} else {
			m.send(func(e *engine.Engine) { e.Play() })
		}
		m.playing = !m.playing
	case "home", "0":
		m.send(func(e *engine.Engine) { e.Locate(0) })
		m.scroll, m.acur = 0, 0
	case "T":
		m.tap()
	case "g":
		// Play from the arrange cursor.
		at := m.timing.TickToFrame(m.acur)
		m.send(func(e *engine.Engine) { e.Locate(at) })
	case "up", "k":
		if m.focus == focusArrange && m.sel > 0 {
			m.sel--
		}
	case "down", "j":
		if m.focus == focusArrange && m.sel < len(m.proj.Tracks)-1 {
			m.sel++
		}
	case "-":
		if m.focus == focusArrange && m.zoom < seq.PPQ*4 {
			m.zoom *= 2
			m.acur = m.acur / m.zoom * m.zoom
		}
	case "=", "+":
		if m.focus == focusArrange && m.zoom > seq.PPQ/4 {
			m.zoom /= 2
		}
	case "m":
		m.toggleTrack(func(t *project.Track) *bool { return &t.Mute }, func(t *engine.Track) *bool { return &t.Mute })
	case "s":
		m.toggleTrack(func(t *project.Track) *bool { return &t.Solo }, func(t *engine.Track) *bool { return &t.Solo })
	case "o":
		m.proj.Loop.Enabled = !m.proj.Loop.Enabled
		on := m.proj.Loop.Enabled
		song := m.song
		m.send(func(e *engine.Engine) { song.Loop = on })
		m.dirty = true
	case "ctrl+s":
		m.save()
	}
	return m, nil
}

func (m *Model) toggleTrack(pf func(*project.Track) *bool, ef func(*engine.Track) *bool) {
	if m.sel >= len(m.proj.Tracks) || m.sel >= len(m.song.Tracks) {
		return
	}
	b := pf(&m.proj.Tracks[m.sel])
	*b = !*b
	v, et := *b, m.song.Tracks[m.sel]
	m.send(func(*engine.Engine) { *ef(et) = v })
	m.dirty = true
}

// follow keeps the playhead on screen while playing.
func (m *Model) follow() {
	if !m.playing {
		return
	}
	cells := int64(m.timelineW())
	if cells <= 0 {
		return
	}
	t := m.headTick()
	if t < m.scroll || t >= m.scroll+cells*m.zoom {
		bar := int64(seq.PPQ * m.proj.TimeSig[0])
		m.scroll = t / bar * bar
	}
}

func (m Model) timelineW() int { return m.w - listW - 3 }

func (m Model) View() string {
	if m.w == 0 {
		return ""
	}
	if m.w < minW || m.h < minH {
		msg := fmt.Sprintf("shed needs at least %dx%d. This window is %dx%d.\nMake the window bigger.", minW, minH, m.w, m.h)
		return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, sMuted.Render(msg))
	}
	top := m.topBar()
	bottom := m.statusBar()
	bodyH := m.h - lipgloss.Height(top) - lipgloss.Height(bottom)
	box := func(focused bool) lipgloss.Style {
		if focused {
			return sFocused
		}
		return sBlurred
	}
	if m.pal.on {
		body := box(true).Width(m.w - 2).Height(bodyH - 2).Render(m.paletteView(m.w-2, bodyH-2))
		return lipgloss.JoinVertical(lipgloss.Left, top, body, bottom)
	}
	if m.help {
		body := box(true).Width(m.w - 2).Height(bodyH - 2).Render(m.helpView(m.w-2, bodyH-2))
		return lipgloss.JoinVertical(lipgloss.Left, top, body, bottom)
	}
	if m.edKind == edNone {
		body := box(true).Width(m.w - 2).Height(bodyH - 2).Render(m.arrange(bodyH - 2))
		return lipgloss.JoinVertical(lipgloss.Left, top, body, bottom)
	}
	arrH := min(max(len(m.proj.Tracks)+2+m.laneRows(), 4), (bodyH-2)/3)
	edH := bodyH - arrH - 4
	arr := box(m.focus == focusArrange).Width(m.w - 2).Height(arrH).Render(m.arrange(arrH))
	ed := box(m.focus == focusEditor).Width(m.w - 2).Height(edH).Render(m.editorView(m.w-2, edH))
	return lipgloss.JoinVertical(lipgloss.Left, top, arr, ed, bottom)
}

func (m Model) topBar() string {
	name := m.proj.Name
	if m.dirty {
		name += "*"
	}
	left := sAccent.Render("▟▀▙ shed") + sMuted.Render(" ─ ") + sTitle.Render(name) +
		sMuted.Render(" ─ ") + sText.Render(fmt.Sprintf("%g BPM %d/%d %s", m.proj.BPM, m.proj.TimeSig[0], m.proj.TimeSig[1], m.proj.Key))
	tr := sMuted.Render("■")
	if m.playing {
		tr = sPlay.Render("▶")
	}
	pos := seq.TickToPos(m.headTick(), m.proj.TimeSig[0])
	loop := sMuted.Render("⟲")
	if m.proj.Loop.Enabled {
		loop = sHead.Render("⟲")
	}
	keysOn := ""
	if m.typing {
		keysOn = sRec.Render(m.typingLabel()) + "  "
	}
	right := m.recLabel() + keysOn + m.loadLabel() + tr + " " + sHead.Render(pos.String()) + " " + loop + " " + meter(m.master, 8)
	gap := m.w - lipgloss.Width(left) - lipgloss.Width(right) - 2
	return " " + left + strings.Repeat(" ", max(1, gap)) + right + " "
}

// footerKeys are the hints for whatever has focus, most useful first.
func (m Model) footerKeys() []string {
	switch {
	case m.pal.on:
		return []string{"type", "search", "↑/↓", "choose", "enter", "run", "esc", "close"}
	case m.help:
		return []string{"j/k", "scroll", "?/esc", "close help", "^p", "all actions"}
	case m.typing:
		return []string{"a-;", "play notes", "z/x", "octave", "c/v", "velocity", "R", "record", "space", "play", "esc", "stop typing"}
	case m.focus == focusArrange && m.lane.on:
		return []string{"h/l", "move", "k/j", "raise/lower", "K/J", "x6", "x", "remove point", "X", "clear lane", "v", "volume/pan", "space", "play", "A/esc", "close lane"}
	case m.focus == focusEditor && m.edKind == edInst:
		return []string{"j/k", "param", "h/l", "adjust", "H/L", "x10", "p", "presets", "a", "audition", "i", "keyboard", ":inst", "swap synth", "tab", "tracks", "^z", "undo"}
	case m.focus == focusEditor && m.edKind == edMixer && m.mix.mode == mixPick:
		return []string{"j/k", "choose", "enter", "add effect", "esc", "cancel"}
	case m.focus == focusEditor && m.edKind == edMixer && m.mix.mode == mixFx:
		return []string{"j/k", "param", "h/l", "adjust", "H/L", "x10", "0", "default", "esc", "back to strips", "space", "play"}
	case m.focus == focusEditor && m.edKind == edMixer:
		return []string{"h/l", "strip", "j/k", "row", "[/]", "adjust", "{/}", "more", "enter", "add/edit fx", "x", "remove fx", "m/s", "mute/solo", "tab", "tracks"}
	case m.focus == focusEditor && m.edKind == edDrums:
		return []string{"hjkl", "move", "enter", "step", "[/]", "velocity", "{/}", "swing", ",/.", "steps", "M", "row mute", "y/p", "copy/paste row", "c", "clear row", "i", "keyboard", "space", "play", "tab", "tracks"}
	case m.focus == focusEditor && m.edKind == edTrackPick:
		return []string{"j/k", "choose", "enter", "add track", "esc", "cancel"}
	case m.focus == focusEditor:
		if m.roll.sel.on {
			return []string{"hjkl", "stretch box", "HJKL", "move notes", "x", "delete", "y", "copy", "[/]", "velocity", ",/.", "length", ":transpose", "N", "v/esc", "done"}
		}
		return []string{"hjkl", "move", "enter", "add/remove note", "x", "delete", ",/.", "length", "[/]", "velocity", "HJKL", "move note", "v", "select", "y/p", "copy/paste", "-/=", "grid", "i", "keyboard", "space", "play", "tab", "tracks"}
	}
	return []string{"space", "play", "enter", "edit clip", "N", "new track", "n", "new clip", "I", "instrument", "M", "mixer/fx", "i", "keyboard", "R", "record", "d", "dup", "x", "del", "t", "split", ",/.", "size", "J/K", "move track", "alt+hjkl", "move clip", "o", "loop", "m/s", "mute/solo", ":", "command", "q", "quit"}
}

// statusBar is two lines: the status message (or the command prompt), then
// key hints for whatever has focus.
func (m Model) statusBar() string {
	var line string
	if m.cmdOn {
		line = " " + sKey.Render(":") + sText.Render(tail(m.cmdBuf, m.w-6)) + sAccent.Render("▏")
		if c := m.comp.cands; len(c) > 1 {
			var opts []string
			for i, s := range c {
				s = filepath.Base(strings.TrimSuffix(s, "/")) + map[bool]string{true: "/", false: ""}[strings.HasSuffix(s, "/")]
				if i == m.comp.i {
					s = sSel.Render(s)
				} else {
					s = sMuted.Render(s)
				}
				opts = append(opts, s)
			}
			line += "   " + strings.Join(opts, " ")
		} else {
			line += "   " + sMuted.Render("tab completes, enter runs, esc cancels")
		}
	} else if m.tut.on {
		line = " " + m.tutLine() + "   " + sMuted.Render(m.status)
	} else {
		line = " " + sText.Render(m.status)
	}
	line = pad(ansi.Truncate(line, m.w, "…"), m.w)

	keys := m.footerKeys()
	if !m.pal.on && !m.help {
		keys = append([]string{"^p", "all actions", "?", "help"}, keys...)
	}
	hints := " "
	for i := 0; i < len(keys); i += 2 {
		item := sKey.Render(keys[i]) + " " + sMuted.Render(keys[i+1]) + "  "
		if lipgloss.Width(hints)+lipgloss.Width(item) > m.w {
			break
		}
		hints += item
	}
	return line + "\n" + pad(hints, m.w)
}

// meter draws a peak meter of width cells using block glyphs.
func meter(peak float32, width int) string {
	// map -48..0 dBFS onto the width
	lvl := 0.0
	if peak > 0 {
		db := 20 * log10(float64(peak))
		lvl = (db + 48) / 48
	}
	n := int(lvl*float64(width) + 0.5)
	n = min(max(n, 0), width)
	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i >= n:
			b.WriteString(sMuted.Render("·"))
		case float64(i) >= float64(width)*0.9:
			b.WriteString(sRec.Render("▮"))
		case float64(i) >= float64(width)*0.7:
			b.WriteString(sHead.Render("▮"))
		default:
			b.WriteString(sPlay.Render("▮"))
		}
	}
	return b.String()
}

// loadLabel shows DSP load once it's worth knowing about.
func (m Model) loadLabel() string {
	pct := int(m.load*100 + 0.5)
	switch {
	case pct >= 90:
		return sRec.Render(fmt.Sprintf("CPU %d%%", pct)) + "  "
	case pct >= 60:
		return sHead.Render(fmt.Sprintf("CPU %d%%", pct)) + "  "
	case pct >= 25:
		return sMuted.Render(fmt.Sprintf("CPU %d%%", pct)) + "  "
	}
	return ""
}

// macOptionKeys are what Option+letter types on a US Mac layout when the
// terminal doesn't send Option as Alt (Terminal.app and iTerm2 by default).
var macOptionKeys = map[rune]rune{'˙': 'h', '∆': 'j', '˚': 'k', '¬': 'l', 'Ó': 'H', 'Ô': 'J', '\uf8ff': 'K', 'Ò': 'L'}

// macOption turns those characters back into alt+key.
func macOption(k tea.KeyMsg) tea.KeyMsg {
	if k.Type != tea.KeyRunes || len(k.Runes) != 1 {
		return k
	}
	if r, ok := macOptionKeys[k.Runes[0]]; ok {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: true}
	}
	return k
}
