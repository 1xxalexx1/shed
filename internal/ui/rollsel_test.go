package ui

import (
	"math/rand"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/seq"
)

func TestRollSelectMoveCopyPaste(t *testing.T) {
	m := press(testModel(t, 120, 36), "j", "enter") // bass piano roll
	p := m.proj.Patterns[m.roll.pattern]
	p.Notes = p.Notes[:0]
	m.roll.cur, m.roll.pitch = 0, 45
	m = press(m, "enter", "l", "l", "enter", "l", "l", "k", "enter") // A2 at 0, 2 cells; A#2 at 4 cells
	if len(p.Notes) != 3 {
		t.Fatalf("%d notes", len(p.Notes))
	}
	g := m.roll.grid
	// Box from (0, A2) to (2 cells, A2): two notes.
	m.roll.cur, m.roll.pitch = 0, 45
	m = press(m, "v", "l", "l")
	if ts := m.roll.targets(p); len(ts) != 2 {
		t.Fatalf("selected %d", len(ts))
	}
	m = press(m, "K", "L") // up a semitone, right a cell
	p = m.proj.Patterns[m.roll.pattern]
	moved := 0
	for _, n := range p.Notes {
		if n.Pitch == 46 && (n.Tick == g || n.Tick == 3*g) {
			moved++
		}
	}
	if moved != 2 {
		t.Fatalf("move: %+v", p.Notes)
	}
	// One undo step per move.
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if q := nm.(Model).proj.Patterns[m.roll.pattern]; q.Notes[0].Tick == p.Notes[0].Tick && q.Notes[0].Pitch == p.Notes[0].Pitch && q.Notes[1].Tick == p.Notes[1].Tick {
		t.Fatal("undo did nothing")
	}
	m = press(m, "y", "esc")
	if m.roll.sel.on || len(m.noteClip) != 2 || m.focus != focusEditor {
		t.Fatalf("copy: sel %v clip %d", m.roll.sel.on, len(m.noteClip))
	}
	m.roll.cur = 8 * g
	m = press(m, "p")
	if n := len(m.proj.Patterns[m.roll.pattern].Notes); n != 5 {
		t.Fatalf("paste left %d notes", n)
	}
	nm, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	m = nm.(Model)
	if !m.roll.sel.all {
		t.Fatal("ctrl+a")
	}
	m, _ = typeCmd(m, "transpose -12")
	for _, n := range m.proj.Patterns[m.roll.pattern].Notes {
		if n.Pitch > 46-12 {
			t.Fatalf("transpose left %d", n.Pitch)
		}
	}
	m = press(m, "x")
	if n := len(m.proj.Patterns[m.roll.pattern].Notes); n != 0 {
		t.Fatalf("delete selection left %d", n)
	}
}

func TestSnapAndHumanize(t *testing.T) {
	m := press(testModel(t, 120, 36), "j", "enter")
	p := m.proj.Patterns[m.roll.pattern]
	g := m.roll.grid
	p.Notes = []seq.Note{{Tick: g + 7, Len: g, Pitch: 45, Vel: 100}, {Tick: 3*g - 9, Len: g, Pitch: 48, Vel: 100}}
	m, _ = typeCmd(m, "snap 50")
	if p.Notes[0].Tick != g+3 && p.Notes[0].Tick != g+4 {
		t.Fatalf("half snap %d (%s)", p.Notes[0].Tick, m.status)
	}
	m, _ = typeCmd(m, "snap")
	if p.Notes[0].Tick != g || p.Notes[1].Tick != 3*g {
		t.Fatalf("snap %+v (%s)", p.Notes, m.status)
	}
	if p.Notes[0].Tick+p.Notes[0].Len != g+7+g {
		t.Fatalf("snap moved the note end: %+v", p.Notes[0])
	}
	m.rng = rand.New(rand.NewSource(1))
	m, _ = typeCmd(m, "humanize 100")
	changed := false
	for _, n := range p.Notes {
		if n.Vel != 100 || n.Tick%g != 0 {
			changed = true
		}
		if n.Tick < 0 || n.Tick >= p.Len || n.Vel < 1 || n.Vel > 127 || n.Len < 1 {
			t.Fatalf("bad note %+v", n)
		}
	}
	if !changed || m.proj.Validate() != nil {
		t.Fatalf("humanize did nothing: %+v (%s)", p.Notes, m.status)
	}
	m, _ = typeCmd(m, "snap 0")
	if !strings.Contains(m.status, "Usage") {
		t.Fatal(m.status)
	}
}
