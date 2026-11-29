package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

// holdModel is the bass piano roll in musical typing, with a fake clock.
func holdModel(t *testing.T) (Model, *time.Time) {
	m := press(testModel(t, 140, 40), "j", "e", "i")
	m.roll.cur, m.roll.grid = 2*seq.PPQ*4, seq.PPQ/4
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	return m, &now
}

func fire(m Model, pitch int) Model {
	h := m.holds[pitch]
	if h == nil {
		return m
	}
	nm, _ := m.Update(holdCheckMsg{pitch, h.gen})
	return nm.(Model)
}

func TestHeldKeyMakesOneLongNote(t *testing.T) {
	m, now := holdModel(t)
	p := m.proj.Patterns["bass1"]
	before := len(p.Notes)
	pitch := (m.octave + 1) * 12
	m = press(m, "a")
	// The OS waits ~500 ms, then repeats every ~33 ms.
	*now = now.Add(500 * time.Millisecond)
	for i := 0; i < 30; i++ {
		m = press(m, "a")
		*now = now.Add(33 * time.Millisecond)
	}
	m = fire(m, pitch)
	if len(p.Notes) != before+1 {
		t.Fatalf("held key wrote %d notes, want 1", len(p.Notes)-before)
	}
	n := p.Notes[len(p.Notes)-1]
	if n.Len <= m.roll.grid || n.Tick != 2*seq.PPQ*4 {
		t.Fatalf("note %+v: should be longer than one cell", n)
	}
	if m.holds[pitch] != nil {
		t.Fatal("note still held after release")
	}
	if m.roll.cur != n.Tick+n.Len {
		t.Fatalf("cursor %d, want after the note (%d)", m.roll.cur, n.Tick+n.Len)
	}
	// One undo removes the whole held note.
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if got := len(nm.(Model).proj.Patterns["bass1"].Notes); got != before {
		t.Fatalf("undo left %d notes, want %d", got, before)
	}
}

func TestRetapsAreSeparateNotes(t *testing.T) {
	m, now := holdModel(t)
	p := m.proj.Patterns["bass1"]
	before := len(p.Notes)
	pitch := (m.octave + 1) * 12
	m = press(m, "a")
	*now = now.Add(300 * time.Millisecond)
	m = press(m, "a") // a second tap, no fast repeats follow
	*now = now.Add(repeatGap + time.Millisecond)
	m = fire(m, pitch) // decides it was a retap: starts the second note
	m = fire(m, pitch) // and releases it
	if len(p.Notes) != before+2 {
		t.Fatalf("two taps wrote %d notes, want 2", len(p.Notes)-before)
	}
}

func TestHeldDrumKeyHitsOnce(t *testing.T) {
	m := press(testModel(t, 140, 40), "e", "i") // drum grid, typing
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	p := m.proj.Patterns["beat1"]
	m.drum.step = 1
	before := len(p.Notes)
	for i := 0; i < 10; i++ {
		m = press(m, "d") // clap, auto-repeating
		now = now.Add(40 * time.Millisecond)
	}
	if got := len(p.Notes) - before; got != 1 {
		t.Fatalf("held drum key wrote %d hits, want 1", got)
	}
	_ = inst.Clap
}

func TestHeldKeyWhileRecordingStretchesTheNote(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "countin 0")
	m.sel = 1 // Bass
	m = press(m, "R")
	m = advance(m, 2048)
	if !m.rec.on || !m.playing {
		t.Fatal("not recording")
	}
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	pitch := (m.octave + 1) * 12
	m = press(m, "i", "a")
	h := m.holds[pitch]
	if h == nil || h.pat == "" {
		t.Fatal("typed note not written while recording")
	}
	pat, tick := h.pat, h.tick
	// Hold for about a beat (24000 frames at 120 BPM): repeats every 33 ms.
	now = now.Add(500 * time.Millisecond)
	for f := 0; f < 24000; f += 1600 {
		m = advance(m, 1600)
		m = press(m, "a")
		now = now.Add(33 * time.Millisecond)
	}
	p := m.proj.Patterns[pat]
	i := noteAt(p, tick, pitch)
	if i < 0 {
		t.Fatal("note gone")
	}
	if p.Notes[i].Len < seq.PPQ/2 {
		t.Fatalf("held note is %d ticks, want about a beat", p.Notes[i].Len)
	}
}
