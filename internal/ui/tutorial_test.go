package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTutorialWalkthrough(t *testing.T) {
	m := testModel(t, 120, 36)
	m.dirty = true
	m, _ = typeCmd(m, "tutorial")
	want := func(step int) {
		t.Helper()
		if !m.tut.on || m.tut.step != step {
			t.Fatalf("at step %d (on %v), want %d: %s", m.tut.step, m.tut.on, step, tutSteps[min(m.tut.step, len(tutSteps)-1)].text)
		}
		if !strings.Contains(m.View(), "Tutorial ") {
			t.Fatal("tutorial line not shown")
		}
	}
	want(0)
	m = press(m, " ")
	want(1)
	m = press(m, " ")
	want(2)
	m = press(m, "enter") // cursor starts on Drums
	want(3)
	m = press(m, "l", "enter")
	want(4)
	m = press(m, "tab")
	want(5)
	m = press(m, "j", "enter")
	want(6)
	m = press(m, "i")
	want(7)
	m = press(m, "a", "s", "esc")
	want(8)
	m = press(m, "tab", "I")
	want(9)
	m = press(m, "p", "j", "enter")
	want(10)
	m = press(m, "tab", "M", "j", "j", "j", "j", "enter")
	want(11)
	m = press(m, "enter")
	want(12)
	m = press(m, "tab", "N", "j", "j", "j", "enter")
	want(13)
	m, _ = typeCmd(m, "w "+filepath.Join(t.TempDir(), "tut"))
	if m.tut.on || !strings.Contains(m.status, "Tutorial done") {
		t.Fatalf("not finished: step %d, %s", m.tut.step, m.status)
	}
}

func TestTutorialOff(t *testing.T) {
	m, _ := typeCmd(testModel(t, 120, 36), "tutorial")
	m, _ = typeCmd(m, "tutorial off")
	if m.tut.on {
		t.Fatal("still on")
	}
	_ = tea.KeyMsg{}
}
