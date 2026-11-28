package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestAudioTrackPlaceSplitUndo(t *testing.T) {
	m := press(testModel(t, 140, 40), "N")
	for i := 0; i < 6; i++ { // Audio is the last kind
		m = press(m, "j")
	}
	m = press(m, "enter")
	ti := len(m.proj.Tracks) - 1
	if m.proj.Tracks[ti].Type != "audio" {
		t.Fatalf("picker made %s", m.proj.Tracks[ti].Type)
	}
	m = press(m, "o") // loop off so playback can reach bar 9
	m.acur = 8 * m.bar()
	m, _ = typeCmd(m, "sample "+toneFile(t)) // 0.2 s tone
	cl := m.proj.Tracks[ti].Clips
	if len(cl) != 1 || cl[0].Start != 8*m.bar() || cl[0].Audio != "samples/hit.wav" {
		t.Fatalf("clips %+v (%s)", cl, m.status)
	}
	// Arrange shows the clip name and a waveform.
	m.scroll = 8 * m.bar()
	m.zoom = 960 / 16
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "[hit ") || !strings.ContainsAny(view, "▅▆▇█") {
		t.Fatal("audio clip not drawn")
	}
	// It plays at bar 9.
	for i := 0; i < ti; i++ {
		m.proj.Tracks[i].Mute = true
		m.song.Tracks[i].Mute = true
	}
	m.acur = 8 * m.bar()
	m = press(m, "g", " ")
	m = advance(m, 4096)
	if m.meters[ti] == 0 {
		t.Fatal("audio clip silent")
	}
	m = press(m, " ")
	// enter explains instead of opening an editor; n refuses.
	m = press(m, "enter")
	if m.edKind != edNone || !strings.Contains(m.status, "no editor") {
		t.Fatalf("enter on audio: %v %q", m.edKind, m.status)
	}
	// Split keeps the right half playing from the right place.
	m.acur = cl[0].Start + m.zoom*2
	m = press(m, "t")
	cl = m.proj.Tracks[ti].Clips
	if len(cl) != 2 || cl[1].Offset != m.zoom*2 || cl[1].Audio != cl[0].Audio {
		t.Fatalf("split %+v", cl)
	}
	drain(m)
	if got := len(m.song.Tracks[ti].Audio); got != 2 {
		t.Fatalf("engine has %d audio clips", got)
	}
	m = ctrl(m, tea.KeyCtrlZ)
	m = ctrl(m, tea.KeyCtrlZ)
	if len(m.proj.Tracks[ti].Clips) != 0 {
		t.Fatalf("undo left %+v", m.proj.Tracks[ti].Clips)
	}
	// Audio clips can't go to a synth track.
	m = ctrl(m, tea.KeyCtrlY)
	m.sel, m.acur = ti, 8*m.bar()
	m = press(m, "alt+k")
	if !strings.Contains(m.status, "No audio track above") {
		t.Fatalf("status %q", m.status)
	}
}
