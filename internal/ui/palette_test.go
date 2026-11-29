package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func ctrlP(m Model) Model {
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	return nm.(Model)
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			k = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		}
		nm, _ := m.Update(k)
		m = nm.(Model)
	}
	return m
}

func TestPaletteFindsAndRuns(t *testing.T) {
	m := ctrlP(testModel(t, 120, 36))
	if !m.pal.on {
		t.Fatal("ctrl+p did not open the palette")
	}
	for _, l := range strings.Split(m.View(), "\n") {
		if w := lipgloss.Width(l); w != 120 {
			t.Fatalf("palette line width %d", w)
		}
	}
	m = typeText(m, "reverb")
	if it := m.paletteItems(); len(it) == 0 || !strings.Contains(it[0].name, "Mixer") {
		t.Fatalf("reverb found %+v", it)
	}
	m = press(m, "enter")
	if m.pal.on || m.edKind != edMixer {
		t.Fatalf("enter did not open the mixer: %v %v", m.pal.on, m.edKind)
	}
	// From inside an editor, a tracks-pane action still works.
	m = typeText(ctrlP(m), "new track")
	m = press(m, "enter")
	if m.edKind != edTrackPick {
		t.Fatalf("new track from mixer: %v (%s)", m.edKind, m.status)
	}
	m = press(m, "esc")
	// Commands that need an argument open the prompt pre-filled.
	m = press(typeText(ctrlP(m), "tempo"), "enter")
	if !m.cmdOn || m.cmdBuf != "bpm " {
		t.Fatalf("tempo: cmdOn %v %q", m.cmdOn, m.cmdBuf)
	}
	m = press(typeText(m, "90"), "enter")
	if m.proj.BPM != 90 {
		t.Fatalf("bpm %v", m.proj.BPM)
	}
	// Palette actions are undoable like the keys they stand for.
	m = press(typeText(ctrlP(m), "mute"), "enter")
	if !m.proj.Tracks[m.sel].Mute {
		t.Fatal("mute did not run")
	}
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if nm.(Model).proj.Tracks[m.sel].Mute {
		t.Fatal("mute from palette not undoable")
	}
}

func TestPaletteEditorActionsFirst(t *testing.T) {
	m := ctrlP(press(testModel(t, 120, 36), "j", "enter"))
	if it := m.paletteItems(); it[0].group != "Piano roll" {
		t.Fatalf("first item %+v", it[0])
	}
	m = press(m, "esc")
	if m.pal.on || m.edKind != edRoll || m.focus != focusEditor {
		t.Fatal("esc should only close the palette")
	}
}

func TestFooterShowsActionsHint(t *testing.T) {
	m := testModel(t, 100, 30)
	lines := strings.Split(m.View(), "\n")
	if !strings.Contains(lines[len(lines)-1], "all actions") {
		t.Fatalf("footer: %q", lines[len(lines)-1])
	}
	if !strings.Contains(m.View(), "Getting started") {
		t.Fatal("no quick start card")
	}
}

func TestPaletteF1(t *testing.T) {
	nm, _ := testModel(t, 120, 36).Update(tea.KeyMsg{Type: tea.KeyF1})
	if !nm.(Model).pal.on {
		t.Fatal("F1 did not open the palette")
	}
}

func TestPaletteListsOtherEditorsActions(t *testing.T) {
	m := testModel(t, 120, 36)
	m = typeText(ctrlP(m), "humanize")
	items := m.paletteItems()
	if len(items) == 0 || items[0].cmd != "humanize" {
		t.Fatalf("items %+v", items)
	}
	m = press(typeText(ctrlP(testModel(t, 120, 36)), "copy row"), "enter")
	if !strings.Contains(m.status, "drum clip first") {
		t.Fatal(m.status)
	}
}
