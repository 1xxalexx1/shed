package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/export"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/wav"
)

type exportDoneMsg struct {
	path  string
	secs  float64
	stems int
	err   error
}

// cmdKey handles a key while the : prompt is open.
func (m Model) cmdKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if k.Type == tea.KeyTab {
		m.tabComplete()
		return m, nil
	}
	m.comp = completion{} // any other key ends a completion cycle
	switch k.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		m.cmdOn, m.cmdBuf = false, ""
	case tea.KeyEnter:
		line := strings.TrimSpace(m.cmdBuf)
		m.cmdOn, m.cmdBuf = false, ""
		return m.runCommand(line)
	case tea.KeyBackspace:
		if m.cmdBuf == "" {
			m.cmdOn = false
		} else {
			r := []rune(m.cmdBuf)
			m.cmdBuf = string(r[:len(r)-1])
		}
	case tea.KeySpace:
		m.cmdBuf += " "
	case tea.KeyRunes:
		m.cmdBuf += string(k.Runes)
	}
	return m, nil
}

func (m Model) runCommand(line string) (tea.Model, tea.Cmd) {
	f := strings.Fields(line)
	if len(f) == 0 {
		return m, nil
	}
	switch f[0] {
	case "w":
		if len(f) > 1 {
			m.saveAs(f[1])
		} else {
			m.save()
		}
	case "q":
		if m.rec.on {
			m.status = "Recording. Press R to stop it first, or :q! to keep the take in the autosave and quit."
			return m, nil
		}
		if m.dirty {
			m.status = "Unsaved changes. :w to save, or :q! to quit anyway."
			return m, nil
		}
		return m.quit()
	case "q!":
		// Discarding on purpose still leaves a way back, take included.
		m.stopRecord()
		m.autosave()
		return m.quit()
	case "wq", "x":
		if m.save() {
			return m.quit()
		}
	case "bpm":
		if len(f) != 2 {
			m.status = "Usage: :bpm 96"
			break
		}
		bpm, err := strconv.ParseFloat(f[1], 64)
		if err != nil || bpm < 20 || bpm > 400 {
			m.status = "BPM must be a number from 20 to 400."
			break
		}
		m.setBPM(bpm)
		m.status = fmt.Sprintf("Tempo set to %g BPM.", bpm)
	case "loop":
		if len(f) != 3 {
			m.status = "Usage: :loop 1 5  (from bar 1 up to bar 5)"
			break
		}
		a, err1 := strconv.Atoi(f[1])
		b, err2 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil || a < 1 || b <= a {
			m.status = "Loop bars must be whole numbers with start < end, e.g. :loop 1 5"
			break
		}
		bar := int64(seq.PPQ * m.proj.TimeSig[0])
		m.proj.Loop.Start, m.proj.Loop.End, m.proj.Loop.Enabled = int64(a-1)*bar, int64(b-1)*bar, true
		song, ls, le := m.song, m.proj.Loop.Start, m.proj.Loop.End
		m.send(func(*engine.Engine) { song.Loop, song.LoopStart, song.LoopEnd = true, ls, le })
		m.dirty = true
		m.status = fmt.Sprintf("Looping bars %d to %d.", a, b)
	case "sig":
		n, err := 0, error(nil)
		if len(f) == 2 {
			n, err = strconv.Atoi(strings.TrimSuffix(f[1], "/4"))
		}
		if len(f) != 2 || err != nil || n < 1 || n > 32 {
			m.status = "Usage: :sig 3  (beats per bar, in quarter notes: 3/4, 4/4, 7/4...)"
			break
		}
		m.proj.TimeSig[0] = n
		m.syncEngine()
		m.dirty = true
		m.status = fmt.Sprintf("Time signature %d/4. Clips keep their positions in ticks.", n)
	case "tutorial", "tour":
		m.tutorialCommand(f)
	case "theme":
		m.themeCommand(f)
	case "key":
		if len(f) < 2 {
			m.status = "Usage: :key A min  (shown in the title; doesn't change notes)"
			break
		}
		m.proj.Key = strings.Join(f[1:], " ")
		m.dirty = true
		m.status = "Key set to " + m.proj.Key + "."
	case "name":
		if len(f) < 2 {
			m.status = "Usage: :name My song  (the song's title; :w NAME saves under a new folder)"
			break
		}
		m.proj.Name = strings.Join(f[1:], " ")
		m.dirty = true
		m.status = "Renamed to " + m.proj.Name + "."
	case "export":
		return m.export(f[1:])
	case "track":
		m.trackCommand(f[1:])
	case "import":
		if len(f) < 2 {
			m.status = "Usage: :import path/to/song.mid  (adds a track per MIDI track)"
			break
		}
		m.importMIDI(strings.Join(f[1:], " "))
	case "sample":
		if len(f) < 2 {
			m.status = "Usage: :sample path/to/file.wav"
			break
		}
		m.loadSample(strings.Join(f[1:], " "))
	case "inst":
		if len(f) != 2 {
			m.status = "Usage: :inst pluck|pad|fm|wave"
			break
		}
		m.setInstrument(f[1])
	case "midi":
		m.midiStatus()
	case "clip":
		m.clipCommand(f)
	case "mark", "marker":
		m.markCommand(f)
	case "snap":
		m.snap(f)
	case "humanize", "hum":
		m.humanize(f)
	case "transpose", "tr":
		if len(f) != 2 {
			m.status = "Usage: :transpose N  (semitones; the selection, or the whole open pattern)"
			break
		}
		m.transpose(f[1])
	case "metro", "countin", "quantize":
		m.recCommand(f)
	case "recover":
		m.recover()
	case "undo", "u":
		m.undo()
	case "redo":
		m.redo()
	default:
		m.status = fmt.Sprintf("Unknown command :%s. Try :w, :q, :bpm, :loop, :track, :export.", f[0])
	}
	return m, nil
}

// saveAs saves to a new project directory and keeps working there.
func (m *Model) saveAs(name string) bool {
	dir := name
	if !strings.HasSuffix(dir, ".shed") {
		dir += ".shed"
	}
	if _, err := os.Stat(filepath.Join(dir, "project.toml")); err == nil && dir != m.dir {
		m.status = dir + " already exists. Pick another name."
		return false
	}
	oldDir, oldName := m.dir, m.proj.Name
	m.dir, m.proj.Name = dir, strings.TrimSuffix(filepath.Base(dir), ".shed")
	if !m.save() {
		m.dir, m.proj.Name = oldDir, oldName
		return false
	}
	return true
}

func (m *Model) save() bool {
	if err := m.proj.Save(m.dir); err != nil {
		m.status = "Couldn't save: " + err.Error()
		return false
	}
	m.dirty = false
	clearAutosave(m.dir)
	m.status = "Saved " + m.dir + "."
	return true
}

func (m Model) quit() (tea.Model, tea.Cmd) {
	m.stopRecord() // never leave a half-written take
	m.send(func(e *engine.Engine) { e.Stop() })
	return m, tea.Quit
}

func (m Model) export(args []string) (tea.Model, tea.Cmd) {
	if m.exporting {
		m.status = "Already exporting. Hang on."
		return m, nil
	}
	if len(args) > 0 && args[0] == "midi" {
		m.exportMIDI(args[1:])
		return m, nil
	}
	stems, loop := false, false
	for len(args) > 0 && (args[0] == "stems" || args[0] == "loop") {
		stems, loop = stems || args[0] == "stems", loop || args[0] == "loop"
		args = args[1:]
	}
	path := filepath.Join(m.dir, "renders", m.proj.Name+".wav")
	if loop {
		path = filepath.Join(m.dir, "renders", m.proj.Name+"-loop.wav")
	}
	if stems {
		path = filepath.Join(m.dir, "renders", "stems")
	}
	if len(args) > 0 {
		path = args[0]
		if !stems && filepath.Ext(path) == "" {
			path += ".wav"
		}
	}
	start, end := int64(0), m.proj.Length()
	if loop {
		lp := m.proj.Loop
		if lp.End <= lp.Start {
			m.status = "No loop region to export: [ and ] set it in the tracks pane."
			return m, nil
		}
		start, end = lp.Start, lp.End
	}
	if end <= start {
		m.status = "Nothing to export: the project has no clips."
		return m, nil
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			m.status = "Couldn't export: " + err.Error()
			return m, nil
		}
	}
	// Build a private song now, on the UI goroutine, so the render never
	// shares state with the live engine or later edits.
	const rate = 48000
	song, err := m.proj.BuildSong(rate)
	if err != nil {
		m.status = "Couldn't export: " + err.Error()
		return m, nil
	}
	m.exporting = true
	m.status = "Exporting " + path + "..."
	opts := export.Options{Rate: rate, Format: wav.PCM24, Start: start, End: end, MaxTail: 4}
	if loop {
		opts.MaxTail = 0 // exactly the loop's length, so it repeats cleanly
	}
	if stems {
		// Snapshot now: the render goroutine must not touch the live project.
		snap := m.proj.Clone()
		names := make([]string, len(snap.Tracks))
		for i, t := range snap.Tracks {
			names[i] = t.Name
		}
		return m, func() tea.Msg {
			files, err := export.Stems(path, names, func() (*engine.Song, error) { return snap.BuildSong(rate) }, opts)
			return exportDoneMsg{path: path, stems: len(files), err: err}
		}
	}
	return m, func() tea.Msg {
		secs, err := export.WAV(path, song, opts)
		return exportDoneMsg{path: path, secs: secs, err: err}
	}
}
