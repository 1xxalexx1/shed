package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestAutomationLane(t *testing.T) {
	m := press(testModel(t, 120, 36), "j", "A") // Bass
	if !m.lane.on || m.lane.param != "volume" {
		t.Fatal("A did not open the lane")
	}
	m = press(m, "J") // -6 dB at bar 1
	bar := int64(seq.PPQ * 4)
	m.acur = 4 * bar
	m = press(m, "k", "k") // +2 dB at bar 5
	a := m.proj.Tracks[1].Lane("volume", false)
	if a == nil || len(a.Points) != 2 || a.Points[0].Value != -6 || a.Points[1].Tick != 4*bar {
		t.Fatalf("points %+v", a)
	}
	if a.Points[1].Value != -4 { // started from the curve's value there (-6), +2
		t.Fatalf("second point %v", a.Points[1].Value)
	}
	m.eng.Process(make([]float32, 64), make([]float32, 64))
	if tr := m.song.Tracks[1]; len(tr.VolAuto) != 2 {
		t.Fatalf("engine has %d points", len(tr.VolAuto))
	}
	v := m.View()
	if !strings.Contains(v, "↳ volume") || !strings.Contains(v, "◆") {
		t.Fatalf("lane not drawn:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if w := lipgloss.Width(l); w != 120 {
			t.Fatalf("width %d", w)
		}
	}
	m = press(m, "x")
	if len(m.proj.Tracks[1].Lane("volume", false).Points) != 1 {
		t.Fatal("x did not remove the point")
	}
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if len(nm.(Model).proj.Tracks[1].Lane("volume", false).Points) != 2 {
		t.Fatal("undo did not bring the point back")
	}
	m = press(m, "v", "l", "k")
	if p := m.proj.Tracks[1].Lane("pan", false); p == nil || p.Points[0].Value <= 0 {
		t.Fatalf("pan lane %+v", p)
	}
	// Saved and loaded back.
	if err := m.proj.Save(m.dir); err != nil {
		t.Fatal(err)
	}
	q, err := project.Load(m.dir)
	if err != nil || len(q.Tracks[1].Automation) != 2 {
		t.Fatalf("reload: %v %+v", err, q.Tracks[1].Automation)
	}
	// With the lane open, clicking the row below it still picks Keys.
	m = click(m, 1+3, m.layout().arrY+4) // ruler, Drums, Bass, lane, Keys
	if m.sel != 2 {
		t.Fatalf("click below the lane picked track %d", m.sel)
	}
	m = press(m, "esc")
	if m.lane.on {
		t.Fatal("esc did not close the lane")
	}
}
