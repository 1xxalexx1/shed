package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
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

func press(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
			if r, ok := strings.CutPrefix(k, "alt+"); ok {
				msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r), Alt: true}
			}
		}
		nm, _ := m.Update(msg)
		m = nm.(Model)
	}
	return m
}

func TestEditorLayoutFits(t *testing.T) {
	for _, sz := range [][2]int{{100, 30}, {140, 40}} {
		m := press(testModel(t, sz[0], sz[1]), "j", "e")
		if m.focus != focusEditor || m.roll.pattern != "bass1" {
			t.Fatalf("editor not open on bass1: %+v", m.roll)
		}
		lines := strings.Split(m.View(), "\n")
		if len(lines) != sz[1] {
			t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if w := lipgloss.Width(l); w != sz[0] {
				t.Errorf("%dx%d: line %d is %d wide", sz[0], sz[1], i, w)
			}
		}
	}
}

func TestEditorInsertReachesEngine(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "e")
	before := len(m.proj.Patterns["bass1"].Notes)
	// Move off existing notes: cursor at tick 0 sits on A2; go up to an empty pitch.
	m.roll.pitch = 90
	m = press(m, "l", "enter")
	pat := m.proj.Patterns["bass1"]
	if len(pat.Notes) != before+1 {
		t.Fatalf("notes %d -> %d", before, len(pat.Notes))
	}
	n := pat.Notes[len(pat.Notes)-1]
	if n.Pitch != 90 || n.Tick != seq.PPQ/4 || n.Len != seq.PPQ/4 {
		t.Fatalf("inserted %+v", n)
	}
	m = press(m, ".", ".", "]")
	n = pat.Notes[len(pat.Notes)-1]
	if n.Len != 3*seq.PPQ/4 || n.Vel != 110 {
		t.Fatalf("after edits %+v", n)
	}
	l, r := make([]float32, 64), make([]float32, 64)
	m.eng.Process(l, r)
	found := false
	for _, ev := range m.song.Tracks[1].Events {
		if ev.Pitch == 90 && ev.Kind == seq.NoteOn {
			found = true
		}
	}
	if !found {
		t.Fatal("engine events not updated after edit")
	}
	m = press(m, "x")
	if len(pat.Notes) != before {
		t.Fatal("x did not delete")
	}
	if !m.dirty {
		t.Fatal("edits did not mark project dirty")
	}
}

func TestTabAndEsc(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "tab")
	if m.focus != focusEditor {
		t.Fatal("tab did not open editor")
	}
	m = press(m, "tab")
	if m.focus != focusArrange || m.edKind == edNone {
		t.Fatal("tab did not return to arrange")
	}
	m = press(m, "esc")
	if m.edKind != edNone {
		t.Fatal("esc did not close editor")
	}
}

func TestHelpOverlay(t *testing.T) {
	for _, ctx := range [][]string{{}, {"j", "e"}, {"e"}, {"M"}, {"I"}} {
		for _, sz := range [][2]int{{100, 30}, {160, 45}} {
			m := press(testModel(t, sz[0], sz[1]), ctx...)
			m = press(m, "?")
			if !m.help {
				t.Fatal("? did not open help")
			}
			v := m.View()
			lines := strings.Split(v, "\n")
			if len(lines) != sz[1] {
				t.Fatalf("%v %dx%d: %d lines", ctx, sz[0], sz[1], len(lines))
			}
			for i, l := range lines {
				if lipgloss.Width(l) != sz[0] {
					t.Fatalf("%v %dx%d: line %d width %d", ctx, sz[0], sz[1], i, lipgloss.Width(l))
				}
			}
			if !strings.Contains(v, "Help") || !strings.Contains(v, "Anywhere") {
				t.Fatalf("%v: help content missing", ctx)
			}
			before := len(m.proj.Tracks[0].Clips)
			m = press(m, "x", "n") // ignored while help is open
			if len(m.proj.Tracks[0].Clips) != before {
				t.Fatal("keys leaked through help")
			}
			m = press(m, "esc")
			if m.help {
				t.Fatal("esc did not close help")
			}
		}
	}
}

func TestHelpScrollsToEverything(t *testing.T) {
	m := press(testModel(t, 100, 30), "?")
	if strings.Contains(m.View(), ":theme NAME") {
		t.Skip("everything fits; nothing to scroll")
	}
	for i := 0; i < 60; i++ {
		m = press(m, "j")
	}
	v := m.View()
	if !strings.Contains(v, ":theme NAME") || strings.Contains(v, "more below") {
		t.Fatalf("bottom of help not reachable:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if w := lipgloss.Width(l); w != 100 {
			t.Fatalf("width %d", w)
		}
	}
	m = press(m, "k")
	if m.helpScroll != m.helpMaxScroll()-1 {
		t.Fatalf("k after bottom: %d vs max %d", m.helpScroll, m.helpMaxScroll())
	}
}

func TestLinkedClipHeaderFits(t *testing.T) {
	for _, k := range []string{"k", "j"} { // drums, then bass
		m := testModel(t, 100, 30)
		if k == "j" {
			m = press(m, "j")
		}
		m = press(m, "d", "enter")
		v := m.View()
		if !strings.Contains(v, "linked") {
			t.Fatalf("no linked note:\n%s", v)
		}
		for i, l := range strings.Split(v, "\n") {
			if w := lipgloss.Width(l); w != 100 {
				t.Fatalf("line %d width %d", i, w)
			}
		}
	}
}

func TestInstPanelOpensFromTheEditor(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "enter") // piano roll focused
	if m.focus != focusEditor || m.edKind != edRoll {
		t.Fatalf("setup: focus %v kind %v", m.focus, m.edKind)
	}
	m = press(m, "I")
	if m.edKind != edInst {
		t.Fatalf("I from the roll gave %v (%s)", m.edKind, m.status)
	}
}
