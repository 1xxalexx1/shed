package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/inst"
)

func TestInstPanelEditsReachSynth(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "I") // Bass (pluck)
	if m.edKind != edInst || m.ip.track != 1 {
		t.Fatal("panel not open on bass")
	}
	for _, l := range strings.Split(m.View(), "\n") {
		if lipgloss.Width(l) != 140 {
			t.Fatalf("line width %d", lipgloss.Width(l))
		}
	}
	if !strings.Contains(m.View(), "Cutoff") {
		t.Fatal("params not shown")
	}
	// Cutoff is param 4.
	m = press(m, "j", "j", "j", "j", "L")
	drain(m)
	want := m.proj.Tracks[1].Pluck.Cutoff
	if want != 700 { // 600 + 10 steps of 10 Hz
		t.Fatalf("cutoff %v", want)
	}
	if got := m.song.Tracks[1].Inst.(*inst.Pluck).P.Cutoff; got != want {
		t.Fatalf("live cutoff %v, want %v", got, want)
	}
	// Presets: Acid is the third.
	m = press(m, "p", "j", "j", "enter")
	drain(m)
	if m.proj.Tracks[1].Pluck.Res != 0.85 || m.song.Tracks[1].Inst.(*inst.Pluck).P.Res != 0.85 {
		t.Fatal("preset not applied")
	}
	m = ctrl(m, tea.KeyCtrlZ)
	drain(m)
	if m.song.Tracks[1].Inst.(*inst.Pluck).P.Cutoff != 700 {
		t.Fatal("undo of preset did not restore live params")
	}
}

func TestInstSwapAndUndo(t *testing.T) {
	m := press(testModel(t, 140, 40), "j")
	m, _ = typeCmd(m, "inst fm")
	drain(m)
	if m.proj.Tracks[1].Inst != "fm" {
		t.Fatal("project not switched")
	}
	if _, ok := m.song.Tracks[1].Inst.(*inst.FM); !ok {
		t.Fatalf("live instrument is %T", m.song.Tracks[1].Inst)
	}
	m = ctrl(m, tea.KeyCtrlZ)
	drain(m)
	if _, ok := m.song.Tracks[1].Inst.(*inst.Pluck); !ok || m.proj.Tracks[1].Inst != "pluck" {
		t.Fatalf("undo left %T", m.song.Tracks[1].Inst)
	}
	m, _ = typeCmd(m, "track add pad Strings")
	drain(m)
	if _, ok := m.song.Tracks[3].Inst.(*inst.Pad); !ok || m.proj.Tracks[3].Name != "Strings" {
		t.Fatal("track add pad failed")
	}
	m.sel = 0
	m, _ = typeCmd(m, "inst pad")
	if m.proj.Tracks[0].Inst != "kit" {
		t.Fatal("drum track switched to pad")
	}
}

func TestKitPanel(t *testing.T) {
	m := press(testModel(t, 140, 40), "I")
	if !strings.Contains(m.View(), "Kick tune") {
		t.Fatal("kit params missing")
	}
	m = press(m, "j", "]") // kick tune +0.5
	drain(m)
	if m.proj.Tracks[0].Kit.Kick.Tune != 0.5 || m.kitOf(0).P.Pieces[inst.Kick].Tune != 0.5 {
		t.Fatal("kit tune not applied")
	}
}
