package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadmeTour replays the "Two-minute tour" in README.md.
func TestReadmeTour(t *testing.T) {
	m := testModel(t, 120, 36)
	m = press(m, " ")
	if !m.playing {
		t.Fatal("space did not play")
	}
	m = press(m, "e")
	if m.edKind != edDrums {
		t.Fatal("e did not open the drum grid")
	}
	m = press(m, "l", "enter")
	m = press(m, "tab")
	if m.focus != focusArrange {
		t.Fatal("tab did not return to tracks")
	}
	m = press(m, "j", "enter")
	if m.edKind != edRoll || m.roll.pattern != "bass1" {
		t.Fatal("j, enter did not open the bass piano roll")
	}
	m = press(m, " ")    // stop, so typing step-enters at the cursor
	m.roll.cur = 3 * 960 // an empty spot in the bass pattern
	before := len(m.proj.Patterns["bass1"].Notes)
	m = press(m, "K", "a", "s", "d", "f")
	if got := len(m.proj.Patterns["bass1"].Notes) - before; got != 4 {
		t.Fatalf("typing added %d notes, want 4", got)
	}
	m = press(m, "esc", "tab", "M")
	if m.edKind != edMixer {
		t.Fatal("esc, tab, M did not open the mixer")
	}
	m.mix.row = mxFx0
	m = press(m, "enter", "j", "j", "j", "j", "j", "enter", "l")
	if len(m.proj.Tracks[m.mix.strip].Effects) != 1 || m.proj.Tracks[m.mix.strip].Effects[0].Type != "reverb" {
		t.Fatal("could not add a reverb from the mixer")
	}
	m = press(m, "esc")
	target := filepath.Join(t.TempDir(), "my-song")
	m, _ = typeCmd(m, "w "+target)
	m, cmd := typeCmd(m, "export")
	if cmd == nil {
		t.Fatalf("export did not start: %s", m.status)
	}
	if done := cmd().(exportDoneMsg); done.err != nil {
		t.Fatal(done.err)
	}
	if _, err := os.Stat(filepath.Join(target+".shed", "renders", "my-song.wav")); err != nil {
		t.Fatal(err)
	}
}
