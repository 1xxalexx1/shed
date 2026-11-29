package ui

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/seq"
)

// sSelArea marks empty cells inside a piano-roll selection.
var sSelArea = lipgloss.NewStyle().Foreground(cPatina)

// rollSel is a piano-roll selection: the box between the anchor and the
// cursor (v), or every note (ctrl+a).
type rollSel struct {
	on, all bool
	tick    int64
	pitch   int
}

// selBox returns the selected ticks [t0, t1) and pitches [p0, p1].
func (r *roll) selBox() (t0, t1 int64, p0, p1 int) {
	t0, t1 = min(r.sel.tick, r.cur), max(r.sel.tick, r.cur)+r.grid
	p0, p1 = min(r.sel.pitch, r.pitch), max(r.sel.pitch, r.pitch)
	return
}

func (r *roll) inSel(t int64, pitch int) bool {
	if !r.sel.on {
		return false
	}
	if r.sel.all {
		return true
	}
	t0, t1, p0, p1 := r.selBox()
	return t >= t0 && t < t1 && pitch >= p0 && pitch <= p1
}

// targets are the notes an edit applies to: the selection if there is one,
// else the note under the cursor.
func (r *roll) targets(p *seq.Pattern) []int {
	if !r.sel.on {
		if i := noteAt(p, r.cur, r.pitch); i >= 0 {
			return []int{i}
		}
		return nil
	}
	var out []int
	for i, n := range p.Notes {
		if r.inSel(n.Tick, n.Pitch) {
			out = append(out, i)
		}
	}
	return out
}

// selKey handles the keys that work on several notes at once. It returns
// handled, and whether the pattern changed.
func (m *Model) selKey(k string, p *seq.Pattern) (bool, bool) {
	r := &m.roll
	switch k {
	case "v":
		if r.sel.on {
			r.sel = rollSel{}
			m.status = "Selection off."
		} else {
			r.sel = rollSel{on: true, tick: r.cur, pitch: r.pitch}
			m.status = "Selecting: move to stretch the box, then H/J/K/L move, x delete, y copy, [ ] velocity, , . length. v or esc ends."
		}
		return true, false
	case "ctrl+a":
		r.sel = rollSel{on: true, all: true}
		m.status = fmt.Sprintf("Selected all %d notes.", len(p.Notes))
		return true, false
	case "y":
		ts := r.targets(p)
		if len(ts) == 0 {
			m.status = "Nothing to copy: put the cursor on a note, or select with v."
			return true, false
		}
		first := p.Notes[ts[0]].Tick
		for _, i := range ts {
			first = min(first, p.Notes[i].Tick)
		}
		m.noteClip = m.noteClip[:0]
		for _, i := range ts {
			n := p.Notes[i]
			n.Tick -= first
			m.noteClip = append(m.noteClip, n)
		}
		m.status = fmt.Sprintf("Copied %d notes. p pastes at the cursor.", len(ts))
		return true, false
	case "p":
		if len(m.noteClip) == 0 {
			m.status = "Clipboard is empty: y copies the selection or the note under the cursor."
			return true, false
		}
		placed := 0
		for _, n := range m.noteClip {
			n.Tick += r.cur
			if n.Tick >= p.Len {
				continue
			}
			n.Len = min(n.Len, p.Len-n.Tick)
			if j := noteStartingAt(p, n.Tick, n.Pitch); j >= 0 {
				p.Notes[j] = n
			} else {
				p.Notes = append(p.Notes, n)
			}
			placed++
		}
		m.status = fmt.Sprintf("Pasted %d notes.", placed)
		return true, placed > 0
	}
	if !r.sel.on {
		return false, false
	}
	ts := r.targets(p)
	switch k {
	case "x", "delete", "backspace":
		drop := map[int]bool{}
		for _, i := range ts {
			drop[i] = true
		}
		kept := p.Notes[:0]
		for i, n := range p.Notes {
			if !drop[i] {
				kept = append(kept, n)
			}
		}
		p.Notes = kept
		r.sel = rollSel{}
		m.status = fmt.Sprintf("Deleted %d notes.", len(ts))
		return true, len(ts) > 0
	case "H", "L", "shift+left", "shift+right", "K", "J", "shift+up", "shift+down":
		dt, dp := int64(0), 0
		switch k {
		case "H", "shift+left":
			dt = -r.grid
		case "L", "shift+right":
			dt = r.grid
		case "K", "shift+up":
			dp = 1
		default:
			dp = -1
		}
		for _, i := range ts {
			n := p.Notes[i]
			if n.Tick+dt < 0 || n.Tick+dt >= p.Len || n.Pitch+dp < 0 || n.Pitch+dp > 127 {
				return true, false // would fall off the pattern: move nothing
			}
		}
		for _, i := range ts {
			p.Notes[i].Tick += dt
			p.Notes[i].Pitch += dp
			p.Notes[i].Len = min(p.Notes[i].Len, p.Len-p.Notes[i].Tick)
		}
		if !r.sel.all {
			r.sel.tick, r.sel.pitch = max(0, r.sel.tick+dt), r.sel.pitch+dp
			r.cur, r.pitch = max(0, min(p.Len-r.grid, r.cur+dt)), min(127, max(0, r.pitch+dp))
		}
		return true, len(ts) > 0
	case "[", "]":
		d := 10
		if k == "[" {
			d = -10
		}
		for _, i := range ts {
			p.Notes[i].Vel = min(127, max(1, p.Notes[i].Vel+d))
		}
		return true, len(ts) > 0
	case ",", ".":
		for _, i := range ts {
			n := &p.Notes[i]
			if k == "." {
				n.Len = min(n.Len+r.grid, p.Len-n.Tick)
			} else {
				n.Len = max(min(r.grid, n.Len), n.Len-r.grid)
			}
		}
		return true, len(ts) > 0
	}
	return false, false
}

func noteStartingAt(p *seq.Pattern, t int64, pitch int) int {
	for i, n := range p.Notes {
		if n.Tick == t && n.Pitch == pitch {
			return i
		}
	}
	return -1
}

// transpose moves the selection (or the whole open pattern) by semitones.
func (m *Model) transpose(arg string) {
	n, err := strconv.Atoi(arg)
	if err != nil || n == 0 || n < -48 || n > 48 {
		m.status = "Usage: :transpose N  (semitones, e.g. 12, -5)"
		return
	}
	if m.edKind != edRoll {
		m.status = "Open a clip in the piano roll first (enter on a clip)."
		return
	}
	r := &m.roll
	p := r.pat(m.proj)
	if p == nil {
		return
	}
	ts := r.targets(p)
	what := "selected"
	if !r.sel.on {
		ts = ts[:0]
		for i := range p.Notes {
			ts = append(ts, i)
		}
		what = "all"
	}
	for _, i := range ts {
		if q := p.Notes[i].Pitch + n; q < 0 || q > 127 {
			m.status = "That would push notes off the keyboard."
			return
		}
	}
	for _, i := range ts {
		p.Notes[i].Pitch += n
	}
	if r.sel.on && !r.sel.all {
		r.sel.pitch = min(127, max(0, r.sel.pitch+n))
		r.pitch = min(127, max(0, r.pitch+n))
	}
	m.patternChanged(r.pattern)
	m.status = fmt.Sprintf("Transposed %s %d notes by %+d.", what, len(ts), n)
}
