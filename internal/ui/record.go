package ui

import (
	"fmt"
	"strings"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

// recState is the record/metronome setup. Session settings, not saved.
type recState struct {
	on        bool
	track     int
	quant     int64 // input quantize in ticks, 0 = off
	countBars int
	metro     bool
	held      map[int]heldNote // MIDI notes waiting for their note-off
	took      int              // notes recorded this take
	running   bool             // the engine has been seen counting or playing

	// Audio takes.
	audio     Recorder
	take      string // project-relative file of the take
	takeStart int64  // tick where the file's first frame sits
	takeSkip  int64  // ticks of count-in at the start of the file
	level     float32
}

// Recorder is a running audio capture (device.Recording).
type Recorder interface {
	Stop() (frames, dropped int64, err error)
	Level() float32
}

// RecorderFunc starts capturing to path at rate Hz.
type RecorderFunc func(path string, rate int) (Recorder, error)

// WithRecorder enables audio recording on audio tracks.
func (m Model) WithRecorder(f RecorderFunc) Model {
	m.recorder = f
	return m
}

type heldNote struct {
	tick int64
	vel  int
}

func defaultRec() recState { return recState{quant: seq.Sixteenth, countBars: 1} }

// newClipAt adds an empty 4-bar clip at bar-aligned start on track ti, if
// there is room, and returns its index (or -1).
func (m *Model) newClipAt(ti int, start int64) int {
	t := &m.proj.Tracks[ti]
	start = start / m.bar() * m.bar()
	n := 4 * m.bar()
	if !m.fits(ti, start, n, -1) {
		return -1
	}
	name := m.uniquePattern(t.Name)
	plen := n
	if t.Type == "drums" {
		plen = m.bar()
	}
	m.proj.Patterns[name] = &seq.Pattern{Name: name, Len: plen}
	t.Clips = append(t.Clips, project.Clip{Start: start, Length: n, Pattern: name})
	return len(t.Clips) - 1
}

// toggleRecord starts or stops recording. From a stop it rewinds to the
// bar, counts in and plays; while playing it punches in at once.
func (m *Model) toggleRecord() {
	if m.rec.on {
		m.stopRecord()
		return
	}
	if len(m.proj.Tracks) == 0 {
		return
	}
	ti := m.sel
	if m.focus == focusEditor && (m.edKind == edRoll || m.edKind == edDrums) {
		ti = m.edTrack()
	}
	name := m.proj.Tracks[ti].Name
	at := m.headTick() / m.bar() * m.bar()
	if m.playing {
		at = m.headTick()
	}
	if m.proj.Tracks[ti].Type == "audio" && !m.startTake(at) {
		return
	}
	// The whole take is one undo step.
	m.hist.push(m.proj.Clone())
	m.rec.on, m.rec.track, m.rec.took, m.rec.running = true, ti, 0, m.playing
	m.rec.held = map[int]heldNote{}
	if m.playing {
		m.status = "Recording into " + name + "."
		return
	}
	frame := m.timing.TickToFrame(at)
	bars := m.rec.countBars
	m.send(func(e *engine.Engine) {
		e.Locate(frame)
		e.PlayCountIn(bars)
	})
	m.pos, m.playing = frame, bars <= 0
	m.counting = bars > 0
	m.status = fmt.Sprintf("Recording into %s from bar %d. Play with i (typing) or a MIDI keyboard; R or space stops.", name, at/m.bar()+1)
}

func (m *Model) stopRecord() {
	if !m.rec.on {
		return
	}
	for p := range m.rec.held {
		m.recordOff(p)
	}
	m.rec.on = false
	if m.rec.audio != nil {
		if msg := m.finishTake(); msg != "" {
			m.status = msg
			for i := range m.proj.Tracks {
				m.trackChanged(i)
			}
			if m.rec.took == 0 && len(m.hist.undo) > 0 {
				m.hist.undo = m.hist.undo[:len(m.hist.undo)-1]
			}
			return
		}
	}
	if m.rec.took == 0 && len(m.hist.undo) > 0 {
		m.hist.undo = m.hist.undo[:len(m.hist.undo)-1] // nothing recorded: no undo step
		m.status = "Stopped recording. Nothing recorded."
	} else {
		m.status = fmt.Sprintf("Recorded %d notes. ctrl+z undoes the take.", m.rec.took)
	}
	// Recording sent merge updates; resync normally now.
	for i := range m.proj.Tracks {
		m.trackChanged(i)
	}
}

// live reports whether notes played now should be recorded.
func (m *Model) recLive() bool { return m.rec.on && m.playing && !m.counting }

func (m *Model) quantize(t int64) int64 {
	q := m.rec.quant
	if q <= 0 {
		return t
	}
	return (t + q/2) / q * q
}

// recordOn notes a key press. With hold false (musical typing, which has
// no key-up) the note is written at once with a fixed length.
func (m *Model) recordOn(pitch, vel int, hold bool) {
	if !m.recLive() {
		return
	}
	at := m.quantize(m.headTick())
	if hold {
		m.rec.held[pitch] = heldNote{at, vel}
		return
	}
	n := m.rec.quant
	if n <= 0 {
		n = seq.Sixteenth
	}
	m.writeNote(at, n, pitch, vel)
}

// recordOff ends a held (MIDI) note.
func (m *Model) recordOff(pitch int) {
	h, ok := m.rec.held[pitch]
	if !ok {
		return
	}
	delete(m.rec.held, pitch)
	n := m.headTick() - h.tick
	if q := m.rec.quant; q > 0 {
		n = max(q/2, n)
	}
	m.writeNote(h.tick, max(n, seq.PPQ/32), pitch, h.vel)
}

// writeNote records a note at song tick at and says where it landed.
func (m *Model) writeNote(at, n int64, pitch, vel int) (pattern string, local int64, ok bool) {
	ti := m.rec.track
	if ti >= len(m.proj.Tracks) {
		return
	}
	t := &m.proj.Tracks[ti]
	if t.Type == "audio" {
		return // audio tracks record sound, not notes
	}
	ci := m.clipAt(ti, at)
	if ci < 0 {
		if ci = m.newClipAt(ti, at); ci < 0 {
			m.status = "No room for a new clip here: note dropped."
			return
		}
	}
	c := t.Clips[ci]
	p := m.proj.Patterns[c.Pattern]
	if p == nil || p.Len <= 0 {
		return
	}
	local = ((at-c.Start+c.Offset)%p.Len + p.Len) % p.Len
	n = min(n, p.Len-local)
	// Overdubbing the same note again replaces it.
	for i := range p.Notes {
		if p.Notes[i].Tick == local && p.Notes[i].Pitch == pitch {
			p.Notes = append(p.Notes[:i], p.Notes[i+1:]...)
			break
		}
	}
	p.Notes = append(p.Notes, seq.Note{Tick: local, Len: n, Pitch: pitch, Vel: vel})
	m.rec.took++
	m.patternChanged(c.Pattern)
	return c.Pattern, local, true
}

// recCommand handles :metro, :countin and :quantize.
func (m *Model) recCommand(f []string) {
	switch f[0] {
	case "metro":
		on := !m.rec.metro
		if len(f) > 1 {
			on = f[1] == "on"
		}
		m.setMetro(on)
	case "countin":
		var n int
		if len(f) != 2 || func() error { _, err := fmt.Sscan(f[1], &n); return err }() != nil || n < 0 || n > 4 {
			m.status = "Usage: :countin 0-4 (bars)"
			return
		}
		m.rec.countBars = n
		m.status = fmt.Sprintf("Count-in %d bar(s).", n)
	case "quantize":
		vals := map[string]int64{"off": 0, "1/4": seq.PPQ, "1/8": seq.PPQ / 2, "1/16": seq.Sixteenth, "1/32": seq.PPQ / 8}
		q, ok := int64(0), false
		if len(f) == 2 {
			q, ok = vals[f[1]]
		}
		if !ok {
			m.status = "Usage: :quantize off|1/4|1/8|1/16|1/32"
			return
		}
		m.rec.quant = q
		m.status = "Input quantize " + f[1] + "."
	}
}

func (m *Model) setMetro(on bool) {
	m.rec.metro = on
	m.send(func(e *engine.Engine) { e.SetMetronome(on) })
	m.status = "Metronome " + map[bool]string{true: "on", false: "off"}[on] + "."
}

// recLabel is the top-bar record indicator.
func (m *Model) recLabel() string {
	var b []string
	if m.counting {
		beats := int64(m.proj.TimeSig[0])
		fpb := m.timing.FramesPerTick() * seq.PPQ
		left := int64(float64(m.countLeft)/fpb) + 1
		b = append(b, sRec.Render(fmt.Sprintf("COUNT %d", (left-1)%beats+1)))
	} else if m.rec.on {
		b = append(b, sRec.Render("● REC "+m.proj.Tracks[min(m.rec.track, len(m.proj.Tracks)-1)].Name))
	}
	if m.rec.audio != nil {
		b = append(b, sMuted.Render("in ")+meter(m.rec.level, 6))
	}
	if m.rec.metro {
		b = append(b, sHead.Render("♩"))
	}
	if len(b) == 0 {
		return ""
	}
	return strings.Join(b, " ") + "  "
}

// recLen is the length of a tapped note while recording: the quantize
// grid, or a 1/16 with quantize off.
func (m *Model) recLen() int64 {
	if m.rec.quant > 0 {
		return m.rec.quant
	}
	return seq.Sixteenth
}
