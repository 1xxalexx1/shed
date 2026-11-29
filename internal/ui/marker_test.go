package ui

import (
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/project"
)

func TestMarkers(t *testing.T) {
	m := testModel(t, 120, 36)
	m = press(m, "(")
	if !strings.Contains(m.status, "No markers") {
		t.Fatal(m.status)
	}
	bar := m.bar()
	m.acur = 2 * bar
	m, _ = typeCmd(m, "mark chorus")
	m.acur = 0
	m, _ = typeCmd(m, "mark intro")
	m.acur = 2 * bar
	m, _ = typeCmd(m, "mark drop") // renames the one there
	if len(m.proj.Markers) != 2 || m.proj.Markers[0].Name != "intro" || m.proj.Markers[1].Name != "drop" {
		t.Fatalf("%+v", m.proj.Markers)
	}
	if !strings.Contains(m.View(), "▼drop") {
		t.Fatal("marker not on the ruler")
	}
	m.acur = bar
	m = press(m, ")")
	if m.acur != 2*bar {
		t.Fatalf("jumped to %d", m.acur)
	}
	m = press(m, "(")
	if m.acur != 0 {
		t.Fatalf("jumped back to %d", m.acur)
	}
	if err := m.proj.Save(m.dir); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(m.dir)
	if err != nil || len(p.Markers) != 2 || p.Markers[1].Tick != 2*bar {
		t.Fatalf("reloaded %+v %v", p.Markers, err)
	}
	m, _ = typeCmd(m, "mark rm")
	if len(m.proj.Markers) != 1 {
		t.Fatalf("%+v", m.proj.Markers)
	}
	m, _ = typeCmd(m, "mark "+strings.Repeat("x", 30))
	if !strings.Contains(m.status, "1-24") {
		t.Fatal(m.status)
	}
}
