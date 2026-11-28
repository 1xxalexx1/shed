package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/dsp"
)

func drain(m Model) {
	l, r := make([]float32, 32), make([]float32, 32)
	m.eng.Process(l, r)
}

func TestMixerLayout(t *testing.T) {
	for _, sz := range [][2]int{{100, 30}, {140, 40}} {
		m := press(testModel(t, sz[0], sz[1]), "M")
		if m.edKind != edMixer {
			t.Fatal("mixer not open")
		}
		lines := strings.Split(m.View(), "\n")
		if len(lines) != sz[1] {
			t.Fatalf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if lipgloss.Width(l) != sz[0] {
				t.Fatalf("%dx%d: line %d width %d: %q", sz[0], sz[1], i, lipgloss.Width(l), l)
			}
		}
		v := m.View()
		for _, want := range []string{"Master", "Drums", "Vol +0.0 dB", "Pan C"} {
			if !strings.Contains(v, want) {
				t.Errorf("%dx%d: missing %q", sz[0], sz[1], want)
			}
		}
	}
}

func TestMixerLevels(t *testing.T) {
	m := press(testModel(t, 140, 40), "M", "l") // Bass strip
	m = press(m, "{", "[")                      // -3.5 dB
	m = press(m, "j", "}")                      // pan R30
	drain(m)
	if got := m.proj.Tracks[1].VolumeDB; got != -3.5 {
		t.Fatalf("volume %v", got)
	}
	if g := m.song.Tracks[1].Gain; g != dsp.DbToGain(-3.5) {
		t.Fatalf("engine gain %v", g)
	}
	if m.proj.Tracks[1].Pan != 0.3 || m.song.Tracks[1].Pan != 0.3 {
		t.Fatalf("pan %v / %v", m.proj.Tracks[1].Pan, m.song.Tracks[1].Pan)
	}
	// Master strip: rightmost.
	m = press(m, "l", "l", "l", "l", "k", "]")
	drain(m)
	if m.proj.MasterDB != -0.5 { // starter master is -1 dB
		t.Fatalf("master %v", m.proj.MasterDB)
	}
}

func TestMixerEffects(t *testing.T) {
	m := press(testModel(t, 140, 40), "M", "l", "l") // Keys strip
	m.mix.row = mxFx0
	m = press(m, "enter") // picker
	if m.mix.mode != mixPick {
		t.Fatal("picker not open")
	}
	// Pick "delay": the 5th type in Types() order.
	m = press(m, "j", "j", "j", "j", "enter")
	if len(m.proj.Tracks[2].Effects) != 1 || m.proj.Tracks[2].Effects[0].Type != "delay" {
		t.Fatalf("effects %+v", m.proj.Tracks[2].Effects)
	}
	drain(m)
	if len(m.song.Tracks[2].Inserts) != 1 || m.song.Tracks[2].Inserts[0].Kind() != "delay" {
		t.Fatal("live chain missing delay")
	}
	live := m.song.Tracks[2].Inserts[0]
	if m.mix.mode != mixFx {
		t.Fatal("param editor not open after adding")
	}
	m = press(m, "j", "l", "l") // feedback +0.10
	drain(m)
	if fb := m.proj.Tracks[2].Effects[0].Params["feedback"]; fb < 0.449 || fb > 0.451 {
		t.Fatalf("feedback %v", fb)
	}
	if m.song.Tracks[2].Inserts[0] != live {
		t.Fatal("param tweak rebuilt the effect (would cut tails)")
	}
	// Undo the tweaks and the add: chain goes away.
	for i := 0; i < 3; i++ {
		m = ctrl(m, tea.KeyCtrlZ)
	}
	drain(m)
	if len(m.proj.Tracks[2].Effects) != 0 || len(m.song.Tracks[2].Inserts) != 0 {
		t.Fatalf("undo left effects: %d / %d", len(m.proj.Tracks[2].Effects), len(m.song.Tracks[2].Inserts))
	}
	// Redo the add: chain comes back.
	m = ctrl(m, tea.KeyCtrlY)
	drain(m)
	if len(m.song.Tracks[2].Inserts) != 1 {
		t.Fatal("redo did not restore the live chain")
	}
	// Undoing past the add dropped the mixer back to its strips.
	if m.mix.mode != mixStrips {
		t.Fatal("mixer still in param mode for a vanished effect")
	}
	m.mix.row = mxFx0
	m = press(m, "x")
	drain(m)
	if len(m.proj.Tracks[2].Effects) != 0 || len(m.song.Tracks[2].Inserts) != 0 {
		t.Fatal("x did not remove the effect")
	}
}

func TestMasterEffectsSurviveTrackAdd(t *testing.T) {
	m := press(testModel(t, 140, 40), "M")
	m.mix.strip, m.mix.row = len(m.proj.Tracks), mxFx0
	m = press(m, "enter", "j", "j", "j", "j", "j", "enter") // reverb
	m = press(m, "esc", "tab")
	m, _ = typeCmd(m, "track add synth Lead")
	drain(m)
	if len(m.song.MasterInserts) != 1 || m.song.MasterInserts[0].Kind() != "reverb" {
		t.Fatal("master reverb lost after adding a track")
	}
}
