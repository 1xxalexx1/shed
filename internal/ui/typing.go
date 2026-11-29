package ui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

// pianoKeys maps the home row to semitones above C, GarageBand-style:
// white keys on a s d f g h j k l ;, black keys on w e t y u o p.
var pianoKeys = map[string]int{
	"a": 0, "w": 1, "s": 2, "e": 3, "d": 4, "f": 5, "t": 6, "g": 7,
	"y": 8, "h": 9, "u": 10, "j": 11, "k": 12, "o": 13, "l": 14, "p": 15, ";": 16,
}

// drumKeys maps keys to kit pieces on drum tracks.
var drumKeys = map[string]inst.Piece{
	"a": inst.Kick, "s": inst.Snare, "d": inst.Clap, "f": inst.Hat,
	"g": inst.OpenHat, "h": inst.TomLow, "j": inst.TomHigh,
}

type noteOffMsg struct {
	tr    *engine.Track
	pitch int
}

// typingKey handles a key in musical-typing mode. ok=false lets the key fall
// through to normal handling (transport, :, tab, ...).
func (m *Model) typingKey(k string) (tea.Cmd, bool) {
	switch k {
	case "esc", "i":
		m.releaseAllHeld()
		m.typing = false
		m.status = "Musical typing off."
		return nil, true
	case "z":
		m.octave = max(0, m.octave-1)
		m.status = fmt.Sprintf("Octave %d.", m.octave)
		return nil, true
	case "x":
		m.octave = min(8, m.octave+1)
		m.status = fmt.Sprintf("Octave %d.", m.octave)
		return nil, true
	case "c":
		m.typeVel = max(10, m.typeVel-10)
		m.status = fmt.Sprintf("Velocity %d.", m.typeVel)
		return nil, true
	case "v":
		m.typeVel = min(127, m.typeVel+10)
		m.status = fmt.Sprintf("Velocity %d.", m.typeVel)
		return nil, true
	}
	ti := m.sel
	if m.focus == focusEditor && (m.edKind == edRoll || m.edKind == edDrums) {
		ti = m.edTrack()
	}
	if ti < 0 || ti >= len(m.proj.Tracks) {
		return nil, false
	}
	var pitch int
	if m.proj.Tracks[ti].Type == "drums" {
		pc, ok := drumKeys[k]
		if !ok {
			return nil, false
		}
		pitch = inst.PieceInfo[pc].Note
		now := m.now()
		if last, ok := m.drumPress[pitch]; ok && now.Sub(last) < repeatGap {
			m.drumPress[pitch] = now
			return nil, true // auto-repeat from a held key: one hit is enough
		}
		if m.drumPress == nil {
			m.drumPress = map[int]time.Time{}
		}
		m.drumPress[pitch] = now
		if m.focus == focusEditor && m.edKind == edDrums && !m.recLive() {
			m.drum.row = pc
			m.typeIntoDrums(m.typeVel)
		}
	} else {
		semi, ok := pianoKeys[k]
		if !ok {
			return nil, false
		}
		pitch = min(127, (m.octave+1)*12+semi)
		if m.recLive() {
			ti = m.rec.track
		}
		return m.pressMelodic(ti, pitch), true
	}
	if m.recLive() {
		ti = m.rec.track
		m.recordOn(pitch, m.typeVel, false)
	}
	return m.audition(ti, pitch), true
}

// audition plays pitch on track ti for a short, fixed time.
func (m *Model) audition(ti, pitch int) tea.Cmd {
	if ti >= len(m.song.Tracks) {
		return nil
	}
	tr, vel := m.song.Tracks[ti], m.typeVel
	m.send(func(*engine.Engine) { tr.Inst.NoteOn(pitch, vel) })
	dur := 250 * time.Millisecond
	if m.edKind == edRoll && m.roll.grid > 0 {
		dur = max(120*time.Millisecond, time.Duration(float64(m.roll.grid)*60/(m.timing.BPM*seq.PPQ)*float64(time.Second)))
	}
	return tea.Tick(dur, func(time.Time) tea.Msg { return noteOffMsg{tr, pitch} })
}

// patternTick returns where a typed note lands in the open pattern: the
// playhead (snapped to grid) while playing, else the cursor.
func (m *Model) patternTick(pattern string, track int, grid int64) (int64, bool) {
	p := m.proj.Patterns[pattern]
	if p == nil || !m.playing {
		return 0, false
	}
	head := m.headTick()
	for _, c := range m.proj.Tracks[track].Clips {
		if c.Pattern == pattern && head >= c.Start && head < c.Start+c.Length {
			local := ((head-c.Start+c.Offset)%p.Len + p.Len) % p.Len
			at := (local + grid/2) / grid * grid
			return at % p.Len, true
		}
	}
	return 0, false
}

func (m *Model) typeIntoRoll(pitch, vel int) (int64, bool) {
	r := &m.roll
	p := r.pat(m.proj)
	if p == nil {
		return 0, false
	}
	at, live := m.patternTick(r.pattern, r.track, r.grid)
	if !live {
		at = r.cur
	}
	if noteAt(p, at, pitch) < 0 {
		p.Notes = append(p.Notes, seq.Note{Tick: at, Len: r.grid, Pitch: pitch, Vel: vel})
		m.patternChanged(r.pattern)
	}
	r.pitch = pitch
	if !live {
		r.cur = min(p.Len-r.grid, r.cur+r.grid)
	}
	return at, !live
}

func (m *Model) typeIntoDrums(vel int) {
	d := &m.drum
	p := m.proj.Patterns[d.pattern]
	if p == nil {
		return
	}
	step := d.step
	at, live := m.patternTick(d.pattern, d.track, seq.Sixteenth)
	if live {
		step = int(at / seq.Sixteenth)
	}
	if stepNote(p, d.row, step) < 0 {
		p.Notes = append(p.Notes, seq.Note{Tick: int64(step) * seq.Sixteenth, Len: seq.Sixteenth, Pitch: inst.PieceInfo[d.row].Note, Vel: vel})
		m.patternChanged(d.pattern)
	}
	if !live {
		d.step = min(d.steps(p)-1, d.step+1)
	}
}

func (m *Model) typingLabel() string {
	return fmt.Sprintf("KEYS %s vel %d", project.NoteName((m.octave+1)*12), m.typeVel)
}
