package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/seq"
)

func ctrl(m Model, t tea.KeyType) Model {
	nm, _ := m.Update(tea.KeyMsg{Type: t})
	return nm.(Model)
}

func TestUndoRedoNoteEdit(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "e")
	pat := func() *seq.Pattern { return m.proj.Patterns["bass1"] }
	before := len(pat().Notes)
	m.roll.pitch = 90
	m = press(m, "enter")
	if len(pat().Notes) != before+1 {
		t.Fatal("insert failed")
	}
	m = press(m, "l", "l") // cursor moves: no history entries
	if len(m.hist.undo) != 1 {
		t.Fatalf("history has %d entries, want 1", len(m.hist.undo))
	}
	m = ctrl(m, tea.KeyCtrlZ)
	if len(pat().Notes) != before {
		t.Fatal("undo did not remove note")
	}
	// Engine must reflect the undo.
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	for _, ev := range m.song.Tracks[1].Events {
		if ev.Pitch == 90 {
			t.Fatal("engine still has undone note")
		}
	}
	m = ctrl(m, tea.KeyCtrlY)
	if len(pat().Notes) != before+1 {
		t.Fatal("redo did not restore note")
	}
	m = ctrl(m, tea.KeyCtrlY)
	if m.status != "Nothing to redo." {
		t.Fatalf("status %q", m.status)
	}
}

func TestUndoTrackAddAndMute(t *testing.T) {
	m := testModel(t, 140, 40)
	m = press(m, "m")
	m, _ = typeCmd(m, "track add drums Perc")
	if len(m.proj.Tracks) != 4 {
		t.Fatal("add failed")
	}
	m = ctrl(m, tea.KeyCtrlZ)
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	if len(m.proj.Tracks) != 3 || len(m.song.Tracks) != 3 || m.eng.Song() != m.song {
		t.Fatalf("undo add: %d project tracks, %d engine tracks", len(m.proj.Tracks), len(m.song.Tracks))
	}
	if !m.song.Tracks[0].Mute {
		t.Fatal("mute lost by undoing the later add")
	}
	m, _ = typeCmd(m, "undo")
	m.eng.Process(l, r)
	if m.proj.Tracks[0].Mute || m.song.Tracks[0].Mute {
		t.Fatal(":undo did not unmute")
	}
	if m.sel >= len(m.proj.Tracks) {
		t.Fatal("selection out of range")
	}
}

func TestUndoBPM(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "bpm 140")
	m = ctrl(m, tea.KeyCtrlZ)
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	if m.proj.BPM != 100 || m.timing.BPM != 100 || m.song.Timing.BPM != 100 {
		t.Fatalf("bpm after undo: %v %v %v", m.proj.BPM, m.timing.BPM, m.song.Timing.BPM)
	}
}

func TestUndoClosesEditorOnVanishedPattern(t *testing.T) {
	m := testModel(t, 140, 40)
	m.acur = 9 * seq.PPQ * 4
	m = press(m, "n", "enter") // new drum clip + pattern, editor open on it
	if m.edKind != edDrums {
		t.Fatal("editor not open")
	}
	m = press(m, "esc") // focus back to tracks, editor still shown
	m = ctrl(m, tea.KeyCtrlZ)
	if m.edKind != edNone {
		t.Fatal("editor left open on a pattern that no longer exists")
	}
}
