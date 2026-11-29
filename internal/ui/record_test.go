package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/seq"
)

// advance runs the engine for frames frames and lets the UI poll it.
func advance(m Model, frames int) Model {
	l, r := make([]float32, 512), make([]float32, 512)
	for f := 0; f < frames; f += 512 {
		m.eng.Process(l, r)
	}
	nm, _ := m.Update(tickMsg{})
	return nm.(Model)
}

func TestRecordWithCountIn(t *testing.T) {
	m := testModel(t, 140, 40)
	m.sel = 2 // Keys
	pat := m.proj.Patterns["chords1"]
	before := len(pat.Notes)
	undoBefore := len(m.hist.undo)
	m = press(m, "R")
	m = advance(m, 1024)
	if !m.counting || !strings.Contains(m.View(), "COUNT") {
		t.Fatal("no count-in")
	}
	m = press(m, "i", "a") // during count-in: audition only
	if len(pat.Notes) != before {
		t.Fatal("recorded during the count-in")
	}
	bar := int(m.timing.TickToFrame(seq.PPQ * 4))
	m = advance(m, bar+3000)
	if m.counting || !m.playing || !m.rec.on {
		t.Fatalf("counting %v playing %v rec %v", m.counting, m.playing, m.rec.on)
	}
	if !strings.Contains(m.View(), "REC Keys") {
		t.Fatal("no REC indicator")
	}
	later := time.Now().Add(time.Second) // well after the count-in note
	m.clock = func() time.Time { return later }
	m = press(m, "a", "d") // C4, E4
	if got := len(pat.Notes) - before; got != 2 {
		t.Fatalf("recorded %d notes", got)
	}
	for _, n := range pat.Notes[before:] {
		if n.Tick%seq.Sixteenth != 0 || n.Len != seq.Sixteenth || n.Vel != m.typeVel {
			t.Fatalf("note %+v not quantized to 1/16", n)
		}
	}
	if pat.Notes[before].Pitch != 60 || pat.Notes[before+1].Pitch != 64 {
		t.Fatalf("pitches %d %d", pat.Notes[before].Pitch, pat.Notes[before+1].Pitch)
	}
	m = press(m, "esc", "R")
	if m.rec.on || !strings.Contains(m.status, "Recorded 2 notes") {
		t.Fatalf("stop: %q", m.status)
	}
	if len(m.hist.undo) != undoBefore+1 {
		t.Fatalf("take made %d undo steps", len(m.hist.undo)-undoBefore)
	}
	m = ctrl(m, tea.KeyCtrlZ)
	if len(m.proj.Patterns["chords1"].Notes) != before {
		t.Fatal("undo did not remove the take")
	}
}

func TestRecordCreatesClipAndCancel(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "countin 0")
	m, _ = typeCmd(m, "quantize 1/8")
	if m.rec.countBars != 0 || m.rec.quant != seq.PPQ/2 {
		t.Fatal("settings not applied")
	}
	m.sel = 1         // Bass: clip covers bars 1-8 only
	m = press(m, "o") // starter loops bars 1-4; recording out at bar 13 needs it off
	m.acur = 12 * m.bar()
	m = press(m, "g")
	m = advance(m, 512)
	m = press(m, "R")
	m = advance(m, 2048)
	if !m.playing || !m.rec.on {
		t.Fatal("countin 0 did not start at once")
	}
	m = press(m, "i", "a")
	cl := m.proj.Tracks[1].Clips
	if len(cl) != 2 || cl[1].Start != 12*m.bar() {
		t.Fatalf("clips %+v (%s)", cl, m.status)
	}
	if n := m.proj.Patterns[cl[1].Pattern].Notes; len(n) != 1 || n[0].Tick%(seq.PPQ/2) != 0 {
		t.Fatalf("notes %+v", n)
	}
	// Space stops transport and recording together.
	m = press(m, "esc", " ")
	m = advance(m, 512)
	if m.rec.on || m.playing {
		t.Fatal("space did not stop recording")
	}
	// Space during a count-in cancels it; an empty take leaves no undo step.
	m, _ = typeCmd(m, "countin 2")
	undo := len(m.hist.undo)
	m = press(m, "R")
	m = advance(m, 512)
	m = press(m, " ")
	m = advance(m, 512)
	if m.counting || m.playing || m.rec.on || len(m.hist.undo) != undo {
		t.Fatalf("cancel: counting %v playing %v rec %v undo %d/%d", m.counting, m.playing, m.rec.on, len(m.hist.undo), undo)
	}
}

func TestMetronomeToggle(t *testing.T) {
	m := press(testModel(t, 140, 40), "C")
	if !m.rec.metro || !strings.Contains(m.View(), "♩") {
		t.Fatal("C did not turn the click on")
	}
	m, _ = typeCmd(m, "metro off")
	if m.rec.metro {
		t.Fatal(":metro off")
	}
	// With every track muted, only the click can move the meter.
	m = press(m, "m", "j", "m", "j", "m", " ")
	m = advance(m, 4096)
	if m.master != 0 {
		t.Fatal("muted song made sound")
	}
	m = press(m, " ", "0", "C", " ")
	m = advance(m, 512)
	if m.master == 0 {
		t.Fatal("no click")
	}
}
