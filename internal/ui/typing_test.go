package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestTypingStepInputPianoRoll(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "e") // bass piano roll
	m.roll.cur = 2 * seq.PPQ * 4                // bar 3
	m.roll.grid = seq.PPQ / 2
	p := m.proj.Patterns["bass1"]
	before := len(p.Notes)
	m = press(m, "i", "x", "a", "e", "g") // octave 5: C5 D#5 G5
	if !m.typing || m.octave != 5 {
		t.Fatalf("typing %v octave %d", m.typing, m.octave)
	}
	if len(p.Notes) != before+3 {
		t.Fatalf("notes %d -> %d", before, len(p.Notes))
	}
	got := p.Notes[len(p.Notes)-3:]
	want := []int{72, 75, 79}
	for i, n := range got {
		if n.Pitch != want[i] || n.Tick != 2*seq.PPQ*4+int64(i)*seq.PPQ/2 || n.Len != seq.PPQ/2 {
			t.Fatalf("note %d = %+v", i, n)
		}
	}
	if m.roll.cur != 2*seq.PPQ*4+3*seq.PPQ/2 {
		t.Fatalf("cursor %d", m.roll.cur)
	}
	// hjkl are piano keys while typing; esc leaves typing mode, editor stays.
	m = press(m, "esc")
	if m.typing || m.focus != focusEditor {
		t.Fatal("esc should stop typing but keep the editor")
	}
	m = press(m, "h")
	if m.roll.cur != 2*seq.PPQ*4+2*seq.PPQ/2 {
		t.Fatal("h did not move the cursor after typing mode ended")
	}
}

func TestTypingAuditionSendsNoteOnAndOff(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "i") // arrange, bass selected
	nm, cmd := m.Update(keyRune('a'))
	m = nm.(Model)
	if cmd == nil {
		t.Fatal("no note-off scheduled")
	}
	drain(m)
	if m.song.Tracks[1].TakePeak() == 0 {
		// One drain renders 32 frames; the attack should already be audible.
		drain(m)
		if m.song.Tracks[1].TakePeak() == 0 {
			t.Fatal("audition made no sound")
		}
	}
	off, ok := cmd().(holdCheckMsg)
	if !ok || off.pitch != 60 {
		t.Fatalf("hold check msg %+v", off)
	}
	nm, _ = m.Update(off)
	if nm.(Model).holds[60] != nil {
		t.Fatal("the hold check did not release the note")
	}
	if len(m.hist.undo) != 0 {
		t.Fatal("auditioning in arrange changed the project")
	}
}

func TestTypingDrums(t *testing.T) {
	m := press(testModel(t, 140, 40), "e", "i") // drum grid
	p := m.proj.Patterns["beat1"]
	m.drum.step = 1
	m = press(m, "d") // clap on step 2
	if stepNote(p, inst.Clap, 1) < 0 || m.drum.step != 2 || m.drum.row != inst.Clap {
		t.Fatalf("clap not placed: step %d row %v", m.drum.step, m.drum.row)
	}
}

func keyRune(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }
