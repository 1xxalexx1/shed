package ui

import (
	"fmt"
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
)

// lastClick remembers the previous press, to spot double clicks.
type lastClick struct {
	x, y int
	at   time.Time
}

const doubleClick = 400 * time.Millisecond

// layout is where the panes sit on screen, matching View.
type layout struct {
	arrY, arrH int // first content row and height of the tracks pane
	edY, edH   int // same for the editor; edH 0 when none is open
}

func (m Model) layout() layout {
	bodyH := m.h - 1 - 2 // top bar, two-line footer
	if m.edKind == edNone {
		return layout{arrY: 2, arrH: bodyH - 2}
	}
	arrH := min(max(len(m.proj.Tracks)+2+m.laneRows(), 4), (bodyH-2)/3)
	return layout{arrY: 2, arrH: arrH, edY: arrH + 4, edH: bodyH - arrH - 4}
}

func (m Model) mouse(msg tea.MouseMsg) Model {
	if m.cmdOn || m.w < minW || m.h < minH {
		return m
	}
	if m.help {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.helpScroll = max(0, m.helpScroll-3)
		case tea.MouseButtonWheelDown:
			m.helpScroll = min(m.helpMaxScroll(), m.helpScroll+3)
		}
		return m
	}
	if m.pal.on {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.pal.i = max(0, m.pal.i-1)
		case tea.MouseButtonWheelDown:
			m.pal.i = max(0, min(len(m.paletteItems())-1, m.pal.i+1))
		}
		return m
	}
	press := msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft
	drag := msg.Action == tea.MouseActionMotion && msg.Button == tea.MouseButtonLeft
	wheel := 0
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		wheel = -1
	case tea.MouseButtonWheelDown:
		wheel = 1
	}
	if !press && !drag && wheel == 0 {
		return m
	}
	l := m.layout()
	x, y := msg.X-1, msg.Y // x inside the box border
	double := false
	if press {
		double = m.click.x == msg.X && m.click.y == msg.Y && time.Since(m.click.at) < doubleClick
		m.click = lastClick{msg.X, msg.Y, time.Now()}
		if double {
			m.click = lastClick{} // a third click starts over
		}
	}
	switch {
	case y >= l.arrY && y < l.arrY+l.arrH:
		m.arrangeMouse(x, y-l.arrY, l.arrH, press, double, wheel)
	case l.edH > 0 && y >= l.edY && y < l.edY+l.edH:
		if press && m.edKind != edTrackPick {
			m.focus = focusEditor
		}
		m.editorMouse(x, y-l.edY, l.edH, press, drag, wheel)
	}
	return m
}

func (m *Model) arrangeMouse(x, row, h int, press, double bool, wheel int) {
	if wheel != 0 {
		k := map[int]string{-1: "b", 1: "w"}[wheel]
		m.focus = focusArrange
		m.arrangeKey(k)
		return
	}
	if !press {
		return
	}
	tl := x - listW - 1 // timeline cell
	if row == 0 {
		if tl >= 0 {
			at := m.timing.TickToFrame(m.scroll + int64(tl)*m.zoom)
			m.send(func(e *engine.Engine) { e.Locate(at) })
			m.pos = at
		}
		return
	}
	first := max(0, m.sel-(h-2-m.laneRows()))
	ti := first + row - 1
	if m.lane.on {
		switch selRow := m.sel - first + 1; {
		case row == selRow+1: // the lane: just move the cursor
			if tl >= 0 {
				m.focus = focusArrange
				m.acur = m.scroll + int64(tl)*m.zoom
			}
			return
		case row > selRow+1:
			ti--
		}
	}
	if ti >= len(m.proj.Tracks) {
		return
	}
	m.focus = focusArrange
	m.sel = ti
	if tl < 0 {
		// Mute and solo sit right after the name.
		nameW := len(fmt.Sprintf("%d %-9s", ti+1, trunc(m.proj.Tracks[ti].Name, 9)))
		switch x {
		case nameW + 1:
			m.toggleTrack(func(t *project.Track) *bool { return &t.Mute }, func(t *engine.Track) *bool { return &t.Mute })
		case nameW + 3:
			m.toggleTrack(func(t *project.Track) *bool { return &t.Solo }, func(t *engine.Track) *bool { return &t.Solo })
		}
		return
	}
	m.acur = m.scroll + int64(tl)*m.zoom
	if double && m.proj.Tracks[ti].Type != "audio" {
		if clipAt(m.proj.Tracks[ti], m.acur) >= 0 {
			m.openEditor()
		} else {
			m.arrangeKey("n")
		}
	}
}

func clipAt(t project.Track, at int64) int {
	for i, c := range t.Clips {
		if at >= c.Start && at < c.Start+c.Length {
			return i
		}
	}
	return -1
}

func (m *Model) editorMouse(x, row, h int, press, drag bool, wheel int) {
	w := m.w - 2
	// Views settle their own scroll as they draw; draw a copy to learn it.
	c := *m
	c.editorView(w, h)
	switch m.edKind {
	case edRoll:
		r := c.roll
		if wheel != 0 {
			m.roll.pitch = min(127, max(0, m.roll.pitch-3*wheel))
			return
		}
		cx := x - gutterW - 1
		if !press || row < 2 || cx < 0 {
			return
		}
		pitch := r.top - (row - 2)
		t := r.scroll + int64(cx)*r.grid
		if p := r.pat(m.proj); p == nil || pitch < 0 || t >= p.Len {
			return
		}
		m.roll.cur, m.roll.pitch = t, pitch
		m.rollKey("enter")
	case edDrums:
		d := c.drum
		if wheel != 0 {
			m.drumKey(map[int]string{-1: "[", 1: "]"}[wheel])
			return
		}
		if !press || row < 2 || row-2 >= int(inst.NumPieces) {
			return
		}
		pc := inst.Piece(row - 2)
		m.drum.row = pc
		if x == drumLabelW-2 { // the row's M
			m.drumKey("M")
			return
		}
		cx := x - drumLabelW
		if cx < 0 {
			return
		}
		// Each beat is four steps of stepW cells plus one gap.
		beat, in := cx/(4*stepW+1), cx%(4*stepW+1)
		if in >= 4*stepW {
			return
		}
		s := d.scroll + beat*4 + in/stepW
		p := m.proj.Patterns[d.pattern]
		if p == nil || s >= d.steps(p) {
			return
		}
		m.drum.step = s
		m.drumKey("enter")
	case edInst:
		ip := c.ip
		if ip.track >= len(m.proj.Tracks) {
			return
		}
		t := &m.proj.Tracks[ip.track]
		if ip.presets {
			if press && row >= 1 && row-1 < len(project.Presets(t.Inst)) {
				m.ip.preset = row - 1
				m.instKey("enter")
			}
			return
		}
		ps := t.Params()
		if wheel != 0 {
			m.instKey(map[int]string{-1: "l", 1: "h"}[wheel])
			return
		}
		i := ip.scroll + row - 1
		if row < 1 || i >= len(ps) {
			return
		}
		m.ip.param = i
		// Clicking or dragging along the bar sets the value there.
		lw := w
		if t.Wave != nil && w >= 110 {
			lw = w - min(48, w-76) - 1
		}
		barX, barW := 2+9+1+18+1, max(10, min(36, lw-50))
		if bx := x - barX; bx >= 0 && bx < barW && (press || drag) {
			p := ps[i]
			v := p.Min + (float64(bx)+0.5)/float64(barW)*(p.Max-p.Min)
			if p.Step > 0 {
				v = math.Round(v/p.Step) * p.Step
			}
			if v = p.Clamp(v); v != p.Get() {
				p.Set(v)
				m.pushInst(ip.track)
			}
		}
	case edMixer:
		m.mixerMouse(c, x, row, w, press, drag, wheel)
	case edTrackPick:
		if press && row >= 1 && row-1 < len(trackKinds) {
			m.tp.i = row - 1
			m.trackPickKey("enter")
		}
	}
}

// mixerMouse handles the mixer: c is a copy drawn at this size.
func (m *Model) mixerMouse(c Model, x, row, w int, press, drag bool, wheel int) {
	if wheel != 0 {
		m.mixKey(map[int]string{-1: "]", 1: "["}[wheel])
		return
	}
	switch m.mix.mode {
	case mixPick:
		if press && row >= 1 && row-1 < len(fx.Types()) {
			m.mix.pick = row - 1
			m.mixKey("enter")
		}
	case mixFx:
		slot := m.mix.row - mxFx0
		es := *m.effectsOf(m.mix.strip)
		if slot < 0 || slot >= len(es) || row < 1 {
			return
		}
		spec, _ := fx.Lookup(es[slot].Type)
		i := row - 1
		if i >= len(spec.Params) {
			return
		}
		m.mix.param = i
		barX, barW := 2+16+1, max(10, min(40, w-44))
		if bx := x - barX; bx >= 0 && bx < barW && (press || drag) {
			p := spec.Params[i]
			v := p.Min + (float64(bx)+0.5)/float64(barW)*(p.Max-p.Min)
			if p.Step > 0 {
				v = math.Round(v/p.Step) * p.Step
			}
			es[slot].Params[p.Name] = p.Clamp(v)
			m.pushParams(m.mix.strip, slot)
			m.dirty = true
		}
	default:
		if !press {
			return
		}
		n := len(m.proj.Tracks)
		vis := max(1, (w-stripW-1)/stripW)
		first := 0
		if c.mix.strip < n && c.mix.strip >= vis {
			first = c.mix.strip - vis + 1
		}
		strip := -1
		switch {
		case x >= w-stripW:
			strip = n
		case x/stripW < vis && first+x/stripW < n:
			strip = first + x/stripW
		}
		r := row - 2 // name and meter come first
		if strip < 0 || r < 0 || r >= mxRows {
			return
		}
		if strip == n && r != mxVol && r < mxFx0 {
			return
		}
		m.mix.strip, m.mix.row = strip, r
		if r >= mxFx0 || r == mxMute || r == mxSolo {
			m.mixKey("enter")
		}
	}
}
