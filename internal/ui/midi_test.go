package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/device"
	"github.com/1xxalexx1/shed/internal/seq"
)

func midi(m Model, kind device.MIDIKind, data, value uint8) Model {
	nm, _ := m.Update(midiMsg{Kind: kind, Data: data, Value: value})
	return nm.(Model)
}

func TestMIDIPlaysAndStepEnters(t *testing.T) {
	ch := make(chan device.MIDIMsg)
	m := testModel(t, 140, 40).WithMIDI(ch, []string{"Keys 49"})
	m, _ = typeCmd(m, "midi")
	if !strings.Contains(m.status, "Keys 49") {
		t.Fatalf("status %q", m.status)
	}
	// Selected Drums: a note sounds and the meter moves.
	m = midi(m, device.MIDINoteOn, 36, 120)
	drain(m)
	drain(m)
	if m.song.Tracks[0].TakePeak() == 0 {
		t.Fatal("MIDI note silent")
	}
	m = midi(m, device.MIDINoteOff, 36, 0)
	if len(m.midi.sounding) != 0 {
		t.Fatal("note still held")
	}
	// Piano roll open, stopped: step entry with the played velocity.
	m = press(m, "j", "enter")
	p := m.proj.Patterns["bass1"]
	before, undo := len(p.Notes), len(m.hist.undo)
	m.roll.cur = 3 * seq.PPQ
	m = midi(m, device.MIDINoteOn, 50, 77)
	m = midi(m, device.MIDINoteOff, 50, 0)
	if len(p.Notes) != before+1 || p.Notes[before].Pitch != 50 || p.Notes[before].Vel != 77 {
		t.Fatalf("step entry: %+v", p.Notes[before:])
	}
	if len(m.hist.undo) != undo+1 {
		t.Fatal("MIDI step entry is not undoable")
	}
	m = ctrl(m, tea.KeyCtrlZ)
	if len(m.proj.Patterns["bass1"].Notes) != before {
		t.Fatal("undo failed")
	}
}

func TestMIDIRecordLengthsAndSustain(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "countin 0")
	m, _ = typeCmd(m, "quantize off")
	m.sel = 2
	pat := m.proj.Patterns["chords1"]
	before := len(pat.Notes)
	m = press(m, "R")
	m = advance(m, 4096)
	beat := int(m.timing.TickToFrame(seq.PPQ))
	start := m.headTick()
	m = midi(m, device.MIDINoteOn, 72, 90)
	m = advance(m, beat) // hold one beat
	m = midi(m, device.MIDINoteOff, 72, 0)
	if len(pat.Notes) != before+1 {
		t.Fatalf("notes %d", len(pat.Notes)-before)
	}
	n := pat.Notes[before]
	if n.Pitch != 72 || n.Vel != 90 || n.Tick != start || n.Len < seq.PPQ-40 || n.Len > seq.PPQ+40 {
		t.Fatalf("note %+v, want tick %d len ~%d", n, start, seq.PPQ)
	}
	// Sustain holds the note past its key-up.
	m = midi(m, device.MIDISustain, 64, 127)
	m = midi(m, device.MIDINoteOn, 74, 90)
	m = midi(m, device.MIDINoteOff, 74, 0)
	if len(pat.Notes) != before+1 || len(m.midi.sounding) != 1 {
		t.Fatal("pedal did not hold the note")
	}
	m = advance(m, beat*2)
	m = midi(m, device.MIDISustain, 64, 0)
	if len(pat.Notes) != before+2 || pat.Notes[before+1].Len < 2*seq.PPQ-40 {
		t.Fatalf("sustained note %+v", pat.Notes[before+1:])
	}
	// Stopping with a key still down writes it out.
	m = midi(m, device.MIDINoteOn, 76, 90)
	m = press(m, "R")
	if len(pat.Notes) != before+3 {
		t.Fatal("held note lost on stop")
	}
}
