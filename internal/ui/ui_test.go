package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
)

func testModel(t *testing.T, w, h int) Model {
	t.Helper()
	p := project.NewStarter("demo")
	song, err := p.BuildSong(48000)
	if err != nil {
		t.Fatal(err)
	}
	m := New(p, t.TempDir(), engine.New(48000, song), song)
	nm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return nm.(Model)
}

func TestLayoutFitsWindow(t *testing.T) {
	for _, sz := range [][2]int{{100, 30}, {140, 40}, {211, 57}} {
		m := testModel(t, sz[0], sz[1])
		lines := strings.Split(m.View(), "\n")
		if len(lines) != sz[1] {
			t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if w := lipgloss.Width(l); w != sz[0] {
				t.Errorf("%dx%d: line %d is %d wide: %q", sz[0], sz[1], i, w, l)
			}
		}
		if v := m.View(); !strings.Contains(v, "Bass") || !strings.Contains(v, "Keys") {
			t.Errorf("%dx%d: track names missing", sz[0], sz[1])
		}
	}
}

func TestTooSmall(t *testing.T) {
	if v := testModel(t, 60, 20).View(); !strings.Contains(v, "Make the window bigger") {
		t.Fatalf("no size notice: %q", v)
	}
}

func TestKeysReachEngine(t *testing.T) {
	m := testModel(t, 140, 40)
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = nm.(Model)
	if !m.proj.Tracks[0].Mute || !m.dirty {
		t.Fatal("m did not mute the selected track")
	}
	nm, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	m = nm.(Model)
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r) // drains the queue on this goroutine
	if !m.eng.Playing() || !m.song.Tracks[0].Mute {
		t.Fatal("commands were not applied by the engine")
	}
}
