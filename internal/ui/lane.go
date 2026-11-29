package ui

import (
	"fmt"
	"math"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
)

// laneState is the automation lane (A) under the selected track.
type laneState struct {
	on    bool
	param string // volume or pan
}

// laneValue is the curve's value at tick, or the fader's when it is empty.
func (m *Model) laneValue(t *project.Track, param string, tick int64) (float64, bool) {
	var pts []engine.AutoPoint
	if a := t.Lane(param, false); a != nil {
		for _, p := range a.Points {
			pts = append(pts, engine.AutoPoint{Tick: p.Tick, V: p.Value})
		}
	}
	if v, ok := engine.AutoValue(pts, tick); ok {
		return v, true
	}
	if param == "pan" {
		return t.Pan, false
	}
	return 0, false
}

func (m *Model) sendAutomation(ti int) {
	if ti >= len(m.song.Tracks) {
		return
	}
	tr := m.song.Tracks[ti]
	vol, pan := m.proj.AutomationOf(ti)
	m.send(func(e *engine.Engine) { e.SetAutomation(tr, vol, pan) })
	m.dirty = true
}

func fmtAuto(param string, v float64) string {
	if param == "pan" {
		return fmtPan(v)
	}
	return fmtDB(v)
}

// laneKey handles keys while the lane is open. Cursor movement falls
// through to the normal tracks-pane keys.
func (m *Model) laneKey(k string) bool {
	ti := m.sel
	if ti >= len(m.proj.Tracks) {
		return false
	}
	t := &m.proj.Tracks[ti]
	lo, hi, _ := project.AutoRange(m.lane.param)
	step := 1.0
	if m.lane.param == "pan" {
		step = 0.05
	}
	d := 0.0
	switch k {
	case "A", "esc":
		m.lane.on = false
		m.status = "Automation lane closed."
		return true
	case "v":
		m.lane.param = map[string]string{"volume": "pan", "pan": "volume"}[m.lane.param]
		m.status = "Automating " + m.lane.param + "."
		return true
	case "k", "up":
		d = step
	case "j", "down":
		d = -step
	case "K", "shift+up":
		d = 6 * step
	case "J", "shift+down":
		d = -6 * step
	case "x", "delete", "backspace":
		if a := t.Lane(m.lane.param, false); a != nil && a.DeletePoint(m.acur) {
			m.sendAutomation(ti)
			m.status = "Point removed."
		} else {
			m.status = "No point under the cursor (points show as ◆)."
		}
		return true
	case "X":
		if a := t.Lane(m.lane.param, false); a != nil && len(a.Points) > 0 {
			a.Points = nil
			m.sendAutomation(ti)
			m.status = "Cleared " + m.lane.param + " automation on " + t.Name + "."
		}
		return true
	default:
		return false
	}
	v, _ := m.laneValue(t, m.lane.param, m.acur)
	v = math.Round((v+d)/step) * step
	v = math.Max(lo, math.Min(hi, v))
	t.Lane(m.lane.param, true).SetPoint(m.acur, v)
	m.sendAutomation(ti)
	m.status = fmt.Sprintf("%s %s at the cursor.", m.lane.param, fmtAuto(m.lane.param, v))
	return true
}

var laneGlyphs = []rune("▁▂▃▄▅▆▇█")

// laneRow draws the open lane for track ti across tw timeline cells.
func (m *Model) laneRow(ti, tw int) string {
	t := &m.proj.Tracks[ti]
	lo, hi, _ := project.AutoRange(m.lane.param)
	a := t.Lane(m.lane.param, false)
	at := map[int64]bool{}
	if a != nil {
		for _, p := range a.Points {
			at[p.Tick/m.zoom] = true
		}
	}
	tc := trackColors[ti%len(trackColors)]
	curve := lipgloss.NewStyle().Foreground(tc)
	pt := lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	label := "  ↳ " + m.lane.param
	if a == nil || len(a.Points) == 0 {
		label += " (flat)"
	}
	cells := make([]string, tw)
	for c := range cells {
		tick := m.scroll + int64(c)*m.zoom
		v, set := m.laneValue(t, m.lane.param, tick)
		frac := (v - lo) / (hi - lo)
		g := laneGlyphs[min(len(laneGlyphs)-1, max(0, int(frac*float64(len(laneGlyphs)))))]
		st := curve
		if !set {
			st = sMuted
		}
		ch := string(g)
		if at[tick/m.zoom] {
			ch, st = "◆", pt
		}
		if tick == m.acur && m.focus == focusArrange {
			st = sSel
		}
		cells[c] = st.Render(ch)
	}
	var row string
	for _, c := range cells {
		row += c
	}
	return sAccent.Render(pad(trunc(label, listW), listW)) + sMuted.Render("│") + row
}

// laneRows is 1 while the lane takes a row in the tracks pane.
func (m Model) laneRows() int {
	if m.lane.on {
		return 1
	}
	return 0
}

func (m *Model) openLane() {
	if len(m.proj.Tracks) == 0 {
		return
	}
	m.focus = focusArrange
	if !m.lane.on {
		m.lane = laneState{on: true, param: "volume"}
	} else {
		m.lane.on = false
		return
	}
	m.status = "Automation: h/l move, k/j raise/lower the value at the cursor (K/J more), x removes a point, v volume/pan, A closes."
}
