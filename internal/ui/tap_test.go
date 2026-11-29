package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTapTempo(t *testing.T) {
	m := testModel(t, 120, 36)
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		m = press(m, "T")
		now = now.Add(500 * time.Millisecond) // 120 BPM
	}
	if m.proj.BPM != 120 || m.timing.BPM != 120 {
		t.Fatalf("bpm %v (%s)", m.proj.BPM, m.status)
	}
	now = now.Add(3 * time.Second) // a pause starts over
	for i := 0; i < 3; i++ {
		m = press(m, "T")
		now = now.Add(600 * time.Millisecond) // 100 BPM
	}
	if m.proj.BPM != 100 {
		t.Fatalf("bpm %v after restart", m.proj.BPM)
	}
	m = press(m, "e", "T") // works from the editor too
	if len(m.taps) != 4 {
		t.Fatalf("taps %d in the editor", len(m.taps))
	}
}

func TestTapTempoIsOneUndoStep(t *testing.T) {
	m := testModel(t, 120, 36)
	orig := m.proj.BPM
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		nm, _ := m.Update(keyMsg("T"))
		m = nm.(Model)
		now = now.Add(time.Duration(800-100*i) * time.Millisecond) // every tap moves the tempo
	}
	if m.proj.BPM == orig {
		t.Fatal("taps did nothing")
	}
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = nm.(Model)
	if m.proj.BPM != orig {
		t.Fatalf("one undo gave %v, want %v", m.proj.BPM, orig)
	}
}

func TestStatusClearsOnTheNextKey(t *testing.T) {
	m := testModel(t, 120, 36)
	nm, _ := m.Update(keyMsg("x")) // no clip under the cursor at the start? any message will do
	m = nm.(Model)
	m.status = "old news"
	nm, _ = m.Update(keyMsg("l"))
	if s := nm.(Model).status; s == "old news" {
		t.Fatal("status was not cleared")
	}
}
