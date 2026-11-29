package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/seq"
)

func TestMoveTracks(t *testing.T) {
	m := press(testModel(t, 140, 40), "j") // Bass
	bassEng := m.song.Tracks[1]
	m = press(m, "J")
	drain(m)
	if m.proj.Tracks[2].Name != "Bass" || m.proj.Tracks[1].Name != "Keys" || m.sel != 2 {
		t.Fatalf("order %s %s %s sel %d", m.proj.Tracks[0].Name, m.proj.Tracks[1].Name, m.proj.Tracks[2].Name, m.sel)
	}
	if m.song.Tracks[2] != bassEng {
		t.Fatal("engine track did not move with the project track")
	}
	m = press(m, "J")
	if !strings.Contains(m.status, "edge") {
		t.Fatalf("status %q", m.status)
	}
	m = press(m, "K", "K")
	if m.proj.Tracks[0].Name != "Bass" || m.sel != 0 {
		t.Fatal("K did not move up")
	}
	// The open editor follows its track.
	m = press(m, "enter") // bass piano roll
	m = press(m, "tab", "J")
	if m.roll.track != 1 || m.proj.Tracks[m.roll.track].Name != "Bass" {
		t.Fatalf("roll track %d", m.roll.track)
	}
	m = ctrl(m, tea.KeyCtrlZ)
	drain(m)
	if m.proj.Tracks[0].Name != "Bass" {
		t.Fatal("undo did not restore the order")
	}
}

func TestShiftWholeTrack(t *testing.T) {
	m := press(testModel(t, 140, 40), "j") // Bass, clip at 0
	m = press(m, "H")
	if !strings.Contains(m.status, "start") {
		t.Fatal("moved before zero")
	}
	m = press(m, "L", "L")
	if s := m.proj.Tracks[1].Clips[0].Start; s != 2*m.zoom {
		t.Fatalf("start %d", s)
	}
	// w/b now jump bars.
	m.acur = 0
	m = press(m, "w")
	if m.acur != seq.PPQ*4 {
		t.Fatalf("w went to %d", m.acur)
	}
	m = press(m, "b")
	if m.acur != 0 {
		t.Fatal("b did not go back")
	}
}

func TestMoveClipBetweenTracks(t *testing.T) {
	m := testModel(t, 140, 40)
	// Make room: Keys' clip goes away, then Bass' clip moves down onto Keys.
	m.sel = 2
	m = press(m, "x")
	m.sel = 1
	m = press(m, "alt+j")
	drain(m)
	if len(m.proj.Tracks[1].Clips) != 0 || len(m.proj.Tracks[2].Clips) != 1 || m.sel != 2 {
		t.Fatalf("clip did not move: %s", m.status)
	}
	if m.proj.Tracks[2].Clips[0].Pattern != "bass1" {
		t.Fatal("wrong clip moved")
	}
	// Moving up again lands on Bass, skipping nothing; drum track is skipped
	// for melodic clips.
	m = press(m, "alt+k", "alt+k")
	if m.sel != 1 || !strings.Contains(m.status, "No melodic track above") {
		t.Fatalf("sel %d status %q", m.sel, m.status)
	}
	// Blocked target.
	m.sel = 0
	m = press(m, "alt+j")
	if !strings.Contains(m.status, "No drum track below") {
		t.Fatalf("status %q", m.status)
	}
	// alt+l moves in time.
	m.sel, m.acur = 1, 0
	m = press(m, "alt+l")
	if m.proj.Tracks[1].Clips[0].Start != m.zoom {
		t.Fatal("alt+l did not move the clip")
	}
	m.sel, m.acur = 1, m.zoom
	m.proj.Tracks[2].Clips = append(m.proj.Tracks[2].Clips, m.proj.Tracks[1].Clips[0])
	m = press(m, "alt+j")
	if !strings.Contains(m.status, "already has a clip") {
		t.Fatalf("status %q", m.status)
	}
}

func TestRollKMovesNoteUp(t *testing.T) {
	m := press(testModel(t, 140, 40), "j", "enter")
	p := m.proj.Patterns["bass1"]
	m.roll.cur, m.roll.pitch = p.Notes[0].Tick, p.Notes[0].Pitch
	before := p.Notes[0].Pitch
	m = press(m, "K")
	if p.Notes[0].Pitch != before+1 || m.typing {
		t.Fatalf("K in the roll: pitch %d typing %v", p.Notes[0].Pitch, m.typing)
	}
}

func tabs(m Model, line string, n int) Model {
	m = press(m, ":")
	for _, r := range line {
		if r == ' ' {
			nm, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			m = nm.(Model)
			continue
		}
		m = press(m, string(r))
	}
	for i := 0; i < n; i++ {
		m = press(m, "tab")
	}
	return m
}

func TestTabComplete(t *testing.T) {
	m := testModel(t, 140, 40)
	for _, tc := range []struct {
		line string
		tabs int
		want string
	}{
		{"tr", 1, "tra"}, // track, transpose
		{"clip ba", 1, "clip bass1 "},
		{"trac", 1, "track "},
		{"track a", 1, "track add "},
		{"track add w", 1, "track add wave "},
		{"r", 1, "re"}, // recover, redo: common prefix first
		{"r", 2, "recover"},
		{"r", 3, "redo"},
		{"inst p", 1, "inst pad"}, // pad, pluck share nothing more: cycle
		{"inst p", 2, "inst pluck"},
		{"inst p", 3, "inst pad"},
		{"exp", 1, "export "},
		{"export s", 1, "export stems "},
		{"zzz", 1, "zzz"},
	} {
		got := tabs(m, tc.line, tc.tabs).cmdBuf
		if got != tc.want {
			t.Errorf("%q + %d tabs = %q, want %q", tc.line, tc.tabs, got, tc.want)
		}
	}
	// Candidates show while cycling.
	if v := tabs(m, "inst p", 1).View(); !strings.Contains(v, "pluck") {
		t.Error("candidates not shown")
	}
	// Typing after a completion starts fresh.
	mm := tabs(m, "inst p", 2)
	mm = press(mm, "x")
	if mm.comp.cands != nil {
		t.Error("completion state survived a keypress")
	}
}

func TestTabCompletePaths(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "kits", "909"), 0o755)
	os.WriteFile(filepath.Join(dir, "kits", "kick one.wav"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "kits", "notes.txt"), nil, 0o644)
	os.MkdirAll(filepath.Join(dir, "song.shed"), 0o755)
	m := testModel(t, 140, 40)
	got := tabs(m, "sample "+dir+"/ki", 1).cmdBuf
	if got != "sample "+dir+"/kits/" {
		t.Fatalf("dir completion %q", got)
	}
	got = tabs(m, "sample "+dir+"/kits/k", 1).cmdBuf
	if got != "sample "+dir+"/kits/kick one.wav " {
		t.Fatalf("file with space %q", got)
	}
	got = tabs(m, "sample "+dir+"/kits/", 1).cmdBuf // 909/ and kick one.wav, not notes.txt
	if got != "sample "+dir+"/kits/909/" {
		t.Fatalf("listing %q", got)
	}
	got = tabs(m, "w "+dir+"/so", 1).cmdBuf
	if got != "w "+dir+"/song.shed " {
		t.Fatalf(":w completion %q", got)
	}
}

func TestClipTrackMoveWithoutAlt(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "track add pluck Two")
	m.sel = 2 // Keys; Two is below it and empty
	m = press(m, "}")
	if len(m.proj.Tracks[2].Clips) != 0 || len(m.proj.Tracks[3].Clips) != 1 {
		t.Fatalf("} did not move the clip down: %s", m.status)
	}
	m.sel = 3
	m = press(m, "{")
	if len(m.proj.Tracks[2].Clips) != 1 {
		t.Fatalf("{ did not move it back: %s", m.status)
	}
}

func TestMacOptionCharactersMoveClips(t *testing.T) {
	m := testModel(t, 140, 40)
	m.sel, m.acur = 1, 0
	start := m.proj.Tracks[1].Clips[0].Start
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'¬'}}) // Option+l on a Mac
	m = nm.(Model)
	if m.proj.Tracks[1].Clips[0].Start != start+m.zoom {
		t.Fatalf("Option+l (¬) did not move the clip: %s", m.status)
	}
	// In the command line the same character is just text.
	m, _ = typeCmd(m, "name a¬b")
	if m.proj.Name != "a¬b" {
		t.Fatalf("name %q", m.proj.Name)
	}
}
