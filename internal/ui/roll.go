package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

const gutterW = 5

// roll is the piano roll editor state.
type roll struct {
	track   int
	pattern string
	cur     int64 // cursor tick (pattern-relative)
	pitch   int   // cursor pitch
	grid    int64 // ticks per cell
	scroll  int64 // first visible tick
	top     int   // highest visible pitch
	vel     int   // velocity for new notes
	sel     rollSel
}

func (r *roll) pat(p *project.Project) *seq.Pattern { return p.Patterns[r.pattern] }

// openEditor opens the piano roll (or the drum grid, on a drum track) on the
// selected track's clip under the arrange cursor (or its first clip),
// creating a pattern if it has none.
func (m *Model) openEditor() {
	if len(m.proj.Tracks) == 0 {
		return
	}
	t := &m.proj.Tracks[m.sel]
	if t.Type == "audio" {
		m.status = "Audio clips have no editor. Move, trim and split them here; :sample FILE.wav adds one."
		return
	}
	head := m.acur
	name := ""
	for _, c := range t.Clips {
		if name == "" || (head >= c.Start && head < c.Start+c.Length) {
			name = c.Pattern
		}
	}
	bar := int64(seq.PPQ * m.proj.TimeSig[0])
	drums := t.Type == "drums"
	if name == "" {
		name = m.uniquePattern(t.Name)
		plen := 4 * bar
		if drums {
			plen = bar
		}
		m.proj.Patterns[name] = &seq.Pattern{Name: name, Len: plen}
		t.Clips = append(t.Clips, project.Clip{Start: head / bar * bar, Length: 4 * bar, Pattern: name})
		m.dirty = true
		m.trackChanged(m.sel)
	}
	m.focus = focusEditor
	if drums {
		if m.drum.pattern != name || m.drum.track != m.sel {
			m.drum = drumGrid{track: m.sel, pattern: name, vel: 100}
		}
		m.edKind = edDrums
		return
	}
	m.edKind = edRoll
	if m.roll.pattern != name || m.roll.track != m.sel {
		m.roll = roll{track: m.sel, pattern: name, grid: seq.PPQ / 4, pitch: 60, top: 72, vel: 100}
		// Centre the view on the pattern's notes, if any.
		if ns := m.proj.Patterns[name].Notes; len(ns) > 0 {
			lo, hi := 127, 0
			for _, n := range ns {
				lo, hi = min(lo, n.Pitch), max(hi, n.Pitch)
			}
			m.roll.pitch = ns[0].Pitch
			m.roll.top = min(127, (lo+hi)/2+8)
		}
	}
}

func (m *Model) uniquePattern(base string) string {
	b := []rune{}
	for _, r := range strings.ToLower(base) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b = append(b, r)
		}
	}
	if len(b) == 0 {
		b = []rune("pattern")
	}
	for i := 1; ; i++ {
		n := fmt.Sprintf("%s%d", string(b), i)
		if _, ok := m.proj.Patterns[n]; !ok {
			return n
		}
	}
}

// trackChanged recompiles track i and hands the events to the engine.
func (m *Model) trackChanged(i int) {
	if i >= len(m.song.Tracks) {
		return
	}
	ev, tr := m.proj.CompileTrack(i), m.song.Tracks[i]
	if m.proj.Tracks[i].Type == "audio" {
		m.sendAudio(i)
		return
	}
	if m.rec.on && m.playing {
		skip := max(m.rec.quant, seq.Sixteenth)
		m.send(func(e *engine.Engine) { e.MergeEvents(tr, ev, skip) })
		return
	}
	m.send(func(e *engine.Engine) { e.SetEvents(tr, ev) })
}

// patternChanged recompiles every track that uses the edited pattern.
func (m *Model) patternChanged(name string) {
	m.dirty = true
	for i, t := range m.proj.Tracks {
		for _, c := range t.Clips {
			if c.Pattern == name {
				m.trackChanged(i)
				break
			}
		}
	}
}

func noteAt(p *seq.Pattern, tick int64, pitch int) int {
	for i, n := range p.Notes {
		if n.Pitch == pitch && tick >= n.Tick && tick < n.Tick+n.Len {
			return i
		}
	}
	return -1
}

func (m *Model) rollKey(k string) bool {
	r := &m.roll
	p := r.pat(m.proj)
	if p == nil {
		return false
	}
	if ok, ed := m.selKey(k, p); ok {
		if ed {
			m.patternChanged(r.pattern)
		}
		return true
	}
	edited := false
	i := noteAt(p, r.cur, r.pitch)
	switch k {
	case "left", "h":
		r.cur = max(0, r.cur-r.grid)
	case "right", "l":
		r.cur = min(p.Len-r.grid, r.cur+r.grid)
	case "up", "k":
		r.pitch = min(127, r.pitch+1)
	case "down", "j":
		r.pitch = max(0, r.pitch-1)
	case "pgup":
		r.pitch = min(127, r.pitch+12)
	case "pgdown":
		r.pitch = max(0, r.pitch-12)
	case "-":
		if r.grid < seq.PPQ*4 {
			r.grid *= 2
			r.cur = r.cur / r.grid * r.grid
		}
	case "=", "+":
		if r.grid > seq.PPQ/8 {
			r.grid /= 2
		}
	case "enter", "n":
		if i >= 0 {
			p.Notes = append(p.Notes[:i], p.Notes[i+1:]...)
		} else {
			p.Notes = append(p.Notes, seq.Note{Tick: r.cur, Len: r.grid, Pitch: r.pitch, Vel: r.vel})
			if !m.playing {
				m.later = m.audition(r.track, r.pitch)
			}
		}
		edited = true
	case "x", "delete", "backspace":
		if i >= 0 {
			p.Notes = append(p.Notes[:i], p.Notes[i+1:]...)
			edited = true
		}
	case ".", ",":
		if i >= 0 {
			n := &p.Notes[i]
			if k == "." {
				n.Len = min(n.Len+r.grid, p.Len-n.Tick)
			} else {
				n.Len = max(r.grid, n.Len-r.grid)
				if n.Len > p.Len-n.Tick {
					n.Len = p.Len - n.Tick
				}
				if r.cur >= n.Tick+n.Len {
					r.cur = n.Tick
				}
			}
			edited = true
		}
	case "[", "]":
		if i >= 0 {
			d := 10
			if k == "[" {
				d = -10
			}
			p.Notes[i].Vel = min(127, max(1, p.Notes[i].Vel+d))
			r.vel = p.Notes[i].Vel
			edited = true
		}
	case "K", "J", "shift+up", "shift+down":
		if i >= 0 {
			d := 1
			if k == "J" || k == "shift+down" {
				d = -1
			}
			np := p.Notes[i].Pitch + d
			if np >= 0 && np <= 127 {
				p.Notes[i].Pitch, r.pitch = np, np
				edited = true
				if !m.playing {
					m.later = m.audition(r.track, np)
				}
			}
		}
	case "H", "L", "shift+left", "shift+right":
		if i >= 0 {
			n := &p.Notes[i]
			d := r.grid
			if k == "H" || k == "shift+left" {
				d = -d
			}
			if t := n.Tick + d; t >= 0 && t+n.Len <= p.Len {
				n.Tick += d
				r.cur += d
				edited = true
			}
		}
	default:
		return false
	}
	if edited {
		m.patternChanged(r.pattern)
	}
	return true
}

func velGlyph(v int) string {
	switch {
	case v < 40:
		return "░"
	case v < 80:
		return "▒"
	case v < 110:
		return "▓"
	}
	return "█"
}

func isBlack(p int) bool {
	switch p % 12 {
	case 1, 3, 6, 8, 10:
		return true
	}
	return false
}

// view renders the piano roll into w×h cells.
func (m *Model) rollView(w, h int) string {
	r := &m.roll
	p := r.pat(m.proj)
	if p == nil {
		return pad(sMuted.Render("No pattern. Press e on a track."), w)
	}
	cells := w - gutterW - 1
	rows := h - 2
	// Keep the cursor visible.
	if r.cur < r.scroll {
		r.scroll = r.cur
	} else if span := int64(cells) * r.grid; r.cur >= r.scroll+span {
		r.scroll = r.cur - span + r.grid
	}
	r.scroll = r.scroll / r.grid * r.grid
	if r.pitch > r.top {
		r.top = r.pitch
	} else if r.pitch <= r.top-rows {
		r.top = r.pitch + rows - 1
	}

	tc := trackColors[r.track%len(trackColors)]
	noteSt := lipgloss.NewStyle().Foreground(tc)
	tname := ""
	if r.track < len(m.proj.Tracks) {
		tname = m.proj.Tracks[r.track].Name
	}
	info := fmt.Sprintf("grid 1/%d  cursor %s %s", seq.PPQ*4/r.grid, project.NoteName(r.pitch), seq.TickToPos(r.cur, m.proj.TimeSig[0]))
	if i := noteAt(p, r.cur, r.pitch); i >= 0 {
		info += fmt.Sprintf("  vel %d", p.Notes[i].Vel)
	}
	header := sTitle.Render("EDITOR") + sMuted.Render(": Piano roll — ") + noteSt.Render(tname+" / "+r.pattern) + "  " + sMuted.Render(info) + m.linkedNote(r.pattern)

	// Playhead inside this pattern, if a clip using it is under the playhead.
	headCell := -1
	head := m.headTick()
	if r.track < len(m.proj.Tracks) {
		for _, c := range m.proj.Tracks[r.track].Clips {
			if c.Pattern == r.pattern && head >= c.Start && head < c.Start+c.Length && p.Len > 0 {
				local := (head - c.Start) % p.Len
				if local >= r.scroll {
					headCell = int((local - r.scroll) / r.grid)
				}
			}
		}
	}

	bar := int64(seq.PPQ * m.proj.TimeSig[0])
	var ruler strings.Builder
	for c := 0; c < cells; {
		t := r.scroll + int64(c)*r.grid
		if t >= p.Len {
			ruler.WriteString(" ")
			c++
			continue
		}
		if t%bar == 0 {
			l := fmt.Sprintf("%d", t/bar+1)
			if c+len(l) <= cells {
				ruler.WriteString(l)
				c += len(l)
				continue
			}
		}
		if t%seq.PPQ == 0 {
			ruler.WriteString("·")
		} else {
			ruler.WriteString(" ")
		}
		c++
	}
	lines := []string{pad(ansi.Truncate(header, w, "…"), w), strings.Repeat(" ", gutterW) + sMuted.Render("│"+ruler.String())}

	for row := 0; row < rows; row++ {
		pitch := r.top - row
		var g string
		switch {
		case pitch < 0:
			lines = append(lines, strings.Repeat(" ", w))
			continue
		case pitch%12 == 0:
			g = sText.Render(fmt.Sprintf("%-*s", gutterW, project.NoteName(pitch)))
		case isBlack(pitch):
			g = sMuted.Render(strings.Repeat(" ", gutterW-2) + "▐█")
		default:
			g = strings.Repeat(" ", gutterW)
		}
		var b strings.Builder
		for c := 0; c < cells; c++ {
			t := r.scroll + int64(c)*r.grid
			var ch string
			st, empty := sMuted, true
			switch {
			case t >= p.Len:
				ch = " "
			default:
				ch = " "
				if t%seq.PPQ == 0 {
					ch = "┊"
				} else if isBlack(pitch) {
					ch = "·"
				}
				for _, n := range p.Notes {
					if n.Pitch == pitch && n.Tick < t+r.grid && n.Tick+n.Len > t {
						ch, st, empty = velGlyph(n.Vel), noteSt, false
						if r.inSel(n.Tick, n.Pitch) {
							st = sSelArea
						}
						if n.Tick >= t && n.Tick < t+r.grid {
							st = st.Bold(true)
						}
						break
					}
				}
				if empty && !r.sel.all && r.inSel(t, pitch) {
					ch, st = "░", sSelArea
				}
				if c == headCell && empty {
					ch, st = "│", sHead
				}
			}
			if pitch == r.pitch && t <= r.cur && r.cur < t+r.grid && m.focus == focusEditor {
				st = sSel
				if empty {
					ch = "▏"
				}
			}
			b.WriteString(st.Render(ch))
		}
		lines = append(lines, g+sMuted.Render("│")+b.String())
	}
	return strings.Join(lines, "\n")
}

// linkedNote warns when several clips play the open pattern, since an edit
// changes all of them.
func (m *Model) linkedNote(pattern string) string {
	n := 0
	for _, t := range m.proj.Tracks {
		for _, c := range t.Clips {
			if c.Pattern == pattern {
				n++
			}
		}
	}
	if n < 2 {
		return ""
	}
	return "  " + sHead.Render(fmt.Sprintf("linked ×%d", n)) + sMuted.Render(" (edits change every copy; u on a clip unlinks it)")
}
