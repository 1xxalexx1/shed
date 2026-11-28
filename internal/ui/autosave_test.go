package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestAutosaveAndRecover(t *testing.T) {
	m := testModel(t, 140, 40)
	// Unsaved song: no autosave, no directory created.
	m = press(m, "m")
	m.autosave()
	if _, err := os.Stat(autosaveDir(m.dir)); err == nil {
		t.Fatal("autosaved a never-saved song")
	}
	m, _ = typeCmd(m, "w")
	if m.dirty {
		t.Fatal("save failed")
	}
	// Edit, autosave, then make the autosave look newer than the save.
	m = press(m, "s")
	m.autosave()
	past := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(m.dir, "project.toml"), past, past)
	if !AutosaveNewer(m.dir) {
		t.Fatal("autosave not detected as newer")
	}
	// A fresh session on the saved project recovers the solo.
	fresh := testModel(t, 140, 40)
	fresh.dir = m.dir
	fresh.recover()
	if !fresh.proj.Tracks[0].Solo || !fresh.proj.Tracks[0].Mute {
		t.Fatalf("recover did not load autosaved state: %s", fresh.status)
	}
	fresh = ctrl(fresh, tea.KeyCtrlZ)
	if fresh.proj.Tracks[0].Solo {
		t.Fatal("recover was not undoable")
	}
	// Saving clears the autosave.
	m, _ = typeCmd(m, "w")
	if _, err := os.Stat(autosaveDir(m.dir)); !os.IsNotExist(err) {
		t.Fatal("save left the autosave behind")
	}
}
