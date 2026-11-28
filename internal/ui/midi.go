package ui

import (
	"fmt"
	"reflect"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/device"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
)

type midiMsg device.MIDIMsg

// midiState tracks controller notes between their note-on and note-off.
type midiState struct {
	ch        <-chan device.MIDIMsg
	ports     []string
	sustain   bool
	sounding  map[int]*engine.Track // which instrument each held note plays on
	sustained map[int]bool          // released while the pedal was down
}

// WithMIDI connects controller input. ports names the open devices.
func (m Model) WithMIDI(ch <-chan device.MIDIMsg, ports []string) Model {
	m.midi.ch, m.midi.ports = ch, ports
	return m
}

func (m Model) waitMIDI() tea.Cmd {
	ch := m.midi.ch
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return midiMsg(msg)
	}
}

// midiTarget is the track controller notes play: the recording track, the
// open editor's track, or the selected track.
func (m *Model) midiTarget() int {
	if m.rec.on {
		return m.rec.track
	}
	if m.focus == focusEditor && (m.edKind == edRoll || m.edKind == edDrums) {
		return m.edTrack()
	}
	return m.sel
}

// onMIDI handles one controller message. Step entry gets its own undo
// step, like a key press would.
func (m Model) onMIDI(msg midiMsg) Model {
	before := m.proj.Clone()
	m.handleMIDI(device.MIDIMsg(msg))
	if !m.rec.on && !reflect.DeepEqual(before, m.proj) {
		m.hist.push(before)
	}
	return m
}

func (m *Model) handleMIDI(msg device.MIDIMsg) {
	if m.midi.sounding == nil {
		m.midi.sounding, m.midi.sustained = map[int]*engine.Track{}, map[int]bool{}
	}
	pitch, vel := int(msg.Data), int(msg.Value)
	switch msg.Kind {
	case device.MIDINoteOn:
		ti := m.midiTarget()
		if ti < 0 || ti >= len(m.song.Tracks) {
			return
		}
		tr := m.song.Tracks[ti]
		if old := m.midi.sounding[pitch]; old != nil {
			m.send(func(*engine.Engine) { old.Inst.NoteOff(pitch) })
		}
		m.send(func(*engine.Engine) { tr.Inst.NoteOn(pitch, vel) })
		m.midi.sounding[pitch] = tr
		delete(m.midi.sustained, pitch)
		switch {
		case m.recLive():
			m.recordOn(pitch, vel, true)
		case m.playing || m.focus != focusEditor:
		case m.edKind == edRoll:
			m.typeIntoRoll(pitch, vel)
		case m.edKind == edDrums:
			for pc, info := range inst.PieceInfo {
				if info.Note == pitch {
					m.drum.row = inst.Piece(pc)
					m.typeIntoDrums(vel)
				}
			}
		}
	case device.MIDINoteOff:
		if m.midi.sustain {
			m.midi.sustained[pitch] = true
			return
		}
		m.midiRelease(pitch)
	case device.MIDISustain:
		m.midi.sustain = vel >= 64
		if !m.midi.sustain {
			for p := range m.midi.sustained {
				m.midiRelease(p)
			}
			clear(m.midi.sustained)
		}
	}
}

func (m *Model) midiRelease(pitch int) {
	if tr := m.midi.sounding[pitch]; tr != nil {
		m.send(func(*engine.Engine) { tr.Inst.NoteOff(pitch) })
		delete(m.midi.sounding, pitch)
	}
	m.recordOff(pitch)
}

func (m *Model) midiStatus() {
	if len(m.midi.ports) == 0 {
		m.status = "No MIDI input. Plug in a keyboard and restart shed."
		return
	}
	m.status = fmt.Sprintf("MIDI in: %s.", strings.Join(m.midi.ports, ", "))
}
