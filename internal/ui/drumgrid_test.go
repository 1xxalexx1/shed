package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestDrumGridOpensOnDrumTrack(t *testing.T) {
	m := press(testModel(t, 140, 40), "e")
	if m.edKind != edDrums || m.drum.pattern != "beat1" {
		t.Fatalf("kind %v pattern %q", m.edKind, m.drum.pattern)
	}
	for _, sz := range [][2]int{{100, 30}, {140, 40}} {
		m := press(testModel(t, sz[0], sz[1]), "e")
		lines := strings.Split(m.View(), "\n")
		if len(lines) != sz[1] {
			t.Fatalf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if lipgloss.Width(l) != sz[0] {
				t.Fatalf("%dx%d: line %d width %d", sz[0], sz[1], i, lipgloss.Width(l))
			}
		}
		if !strings.Contains(m.View(), "Open hat") {
			t.Fatal("piece labels missing")
		}
	}
}

func TestDrumGridToggleSwingSteps(t *testing.T) {
	m := press(testModel(t, 140, 40), "e")
	p := m.proj.Patterns["beat1"]
	// Clap row, step 2: empty in the starter beat.
	m = press(m, "j", "j", "l")
	if m.drum.row != inst.Clap || m.drum.step != 1 {
		t.Fatalf("cursor at %v/%d", m.drum.row, m.drum.step)
	}
	before := len(p.Notes)
	m = press(m, "enter")
	if len(p.Notes) != before+1 || stepNote(p, inst.Clap, 1) < 0 {
		t.Fatal("step not added")
	}
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	found := false
	for _, ev := range m.song.Tracks[0].Events {
		if ev.Kind == seq.NoteOn && int(ev.Pitch) == inst.PieceInfo[inst.Clap].Note {
			found = true
		}
	}
	if !found {
		t.Fatal("engine events missing new clap")
	}
	m = press(m, "enter")
	if len(p.Notes) != before {
		t.Fatal("second enter did not remove step")
	}
	sw := p.Swing
	m = press(m, "}", "}")
	if p.Swing <= sw {
		t.Fatalf("swing %v -> %v", sw, p.Swing)
	}
	for i := 0; i < 30; i++ {
		m = press(m, "}")
	}
	if p.Swing != 1 {
		t.Fatalf("swing not clamped: %v", p.Swing)
	}
	m = press(m, ".")
	if m.drum.steps(p) != 20 {
		t.Fatalf("steps = %d", m.drum.steps(p))
	}
	for i := 0; i < 10; i++ {
		m = press(m, ",")
	}
	if m.drum.steps(p) != minSteps {
		t.Fatalf("steps not clamped: %d", m.drum.steps(p))
	}
	for _, n := range p.Notes {
		if n.Tick >= p.Len {
			t.Fatal("notes beyond new length kept")
		}
	}
}

func TestDrumRowMuteReachesKit(t *testing.T) {
	m := press(testModel(t, 140, 40), "e", "M")
	if !m.proj.Tracks[0].Kit.Kick.Mute {
		t.Fatal("project kick not muted")
	}
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	if !m.kitOf(0).P.Pieces[inst.Kick].Mute {
		t.Fatal("live kit kick not muted")
	}
}
