package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

const (
	drumLabelW = 13 // "Open hat   M "
	stepW      = 3  // "██ "
	minSteps   = 8
	maxSteps   = 64
)

// drumGrid is the step-sequencer editor state. Steps are 16ths.
type drumGrid struct {
	track   int
	pattern string
	row     inst.Piece
	step    int
	scroll  int // first visible step
	vel     int
}

func (d *drumGrid) steps(p *seq.Pattern) int { return int(p.Len / seq.Sixteenth) }

// stepNote returns the index of the note for piece pc in step s, or -1.
func stepNote(p *seq.Pattern, pc inst.Piece, s int) int {
	note := inst.PieceInfo[pc].Note
	lo, hi := int64(s)*seq.Sixteenth, int64(s+1)*seq.Sixteenth
	for i, n := range p.Notes {
		if n.Pitch == note && n.Tick >= lo && n.Tick < hi {
			return i
		}
	}
	return -1
}

func (m *Model) kitOf(track int) *inst.Kit {
	if track >= len(m.song.Tracks) {
		return nil
	}
	k, _ := m.song.Tracks[track].Inst.(*inst.Kit)
	return k
}

func (m *Model) drumKey(k string) bool {
	d := &m.drum
	p := m.proj.Patterns[d.pattern]
	if p == nil || d.track >= len(m.proj.Tracks) {
		return false
	}
	n := d.steps(p)
	i := stepNote(p, d.row, d.step)
	edited := false
	switch k {
	case "left", "h":
		d.step = max(0, d.step-1)
	case "right", "l":
		d.step = min(n-1, d.step+1)
	case "up", "k":
		d.row = max(0, d.row-1)
	case "down", "j":
		d.row = min(inst.NumPieces-1, d.row+1)
	case "enter", "n":
		if i >= 0 {
			p.Notes = append(p.Notes[:i], p.Notes[i+1:]...)
		} else {
			p.Notes = append(p.Notes, seq.Note{Tick: int64(d.step) * seq.Sixteenth, Len: seq.Sixteenth, Pitch: inst.PieceInfo[d.row].Note, Vel: d.vel})
			if !m.playing {
				m.later = m.audition(d.track, inst.PieceInfo[d.row].Note)
			}
		}
		edited = true
	case "x", "delete", "backspace":
		if i >= 0 {
			p.Notes = append(p.Notes[:i], p.Notes[i+1:]...)
			edited = true
		}
	case "[", "]":
		if i >= 0 {
			dv := 10
			if k == "[" {
				dv = -10
			}
			p.Notes[i].Vel = min(127, max(1, p.Notes[i].Vel+dv))
			d.vel = p.Notes[i].Vel
			edited = true
		}
	case "{", "}":
		dv := 0.05
		if k == "{" {
			dv = -0.05
		}
		sw := min(1, max(0, p.Swing+dv))
		p.Swing = float64(int(sw*100+0.5)) / 100
		edited = true
	case ",", ".":
		ns := n - 4
		if k == "." {
			ns = n + 4
		}
		ns = min(maxSteps, max(minSteps, ns))
		if ns != n {
			p.Len = int64(ns) * seq.Sixteenth
			kept := p.Notes[:0]
			for _, nt := range p.Notes {
				if nt.Tick < p.Len {
					kept = append(kept, nt)
				}
			}
			p.Notes = kept
			d.step = min(d.step, ns-1)
			edited = true
		}
	case "y":
		note := inst.PieceInfo[d.row].Note
		m.rowClip = m.rowClip[:0]
		for _, nt := range p.Notes {
			if nt.Pitch == note {
				m.rowClip = append(m.rowClip, nt)
			}
		}
		m.rowClipOK = true
		m.status = fmt.Sprintf("Copied the %s row (%d hits). p pastes it onto another row.", inst.PieceInfo[d.row].Name, len(m.rowClip))
	case "p", "c":
		if k == "p" && !m.rowClipOK {
			m.status = "Nothing copied yet: y copies the row under the cursor."
			return true
		}
		note := inst.PieceInfo[d.row].Note
		kept := p.Notes[:0]
		for _, nt := range p.Notes {
			if nt.Pitch != note {
				kept = append(kept, nt)
			}
		}
		p.Notes = kept
		if k == "p" {
			for _, nt := range m.rowClip {
				if nt.Tick < p.Len {
					nt.Pitch = note
					nt.Len = min(nt.Len, p.Len-nt.Tick)
					p.Notes = append(p.Notes, nt)
				}
			}
			m.status = "Pasted onto the " + inst.PieceInfo[d.row].Name + " row (replacing it; ctrl+z undoes it)."
		} else {
			m.status = "Cleared the " + inst.PieceInfo[d.row].Name + " row."
		}
		edited = true
	case "M":
		kit := m.proj.Tracks[d.track].Kit
		if kit == nil {
			return true
		}
		pieces := kit.Pieces()
		pc := pieces[d.row]
		pc.Mute = !pc.Mute
		v, row := pc.Mute, d.row
		if ik := m.kitOf(d.track); ik != nil {
			m.send(func(*engine.Engine) { ik.P.Pieces[row].Mute = v })
		}
		m.dirty = true
	default:
		return false
	}
	if edited {
		m.patternChanged(d.pattern)
	}
	return true
}

func (m *Model) drumView(w, h int) string {
	d := &m.drum
	p := m.proj.Patterns[d.pattern]
	if p == nil || d.track >= len(m.proj.Tracks) {
		return pad(sMuted.Render("No pattern. Press e on a track."), w)
	}
	n := d.steps(p)
	// Visible steps, in whole beats (4 steps + 1 gap column per beat).
	vis := max(4, (w-drumLabelW)/(4*stepW+1)*4)
	if d.step < d.scroll {
		d.scroll = d.step / 4 * 4
	} else if d.step >= d.scroll+vis {
		d.scroll = (d.step - vis + 4) / 4 * 4
	}
	tr := m.proj.Tracks[d.track]
	tc := trackColors[d.track%len(trackColors)]
	on := lipgloss.NewStyle().Foreground(tc)

	info := fmt.Sprintf("%d steps  swing %d%%  %s step %d", n, int(p.Swing*100+0.5), inst.PieceInfo[d.row].Label, d.step+1)
	if i := stepNote(p, d.row, d.step); i >= 0 {
		info += fmt.Sprintf("  vel %d", p.Notes[i].Vel)
	}
	lines := []string{pad(ansi.Truncate(sTitle.Render("EDITOR")+sMuted.Render(": Drum grid — ")+on.Render(tr.Name+" / "+d.pattern)+"  "+sMuted.Render(info)+m.linkedNote(d.pattern), w, "…"), w)}

	// Step numbers.
	var ruler strings.Builder
	ruler.WriteString(strings.Repeat(" ", drumLabelW))
	for s := d.scroll; s < min(n, d.scroll+vis); s++ {
		if s%4 == 0 && s > d.scroll {
			ruler.WriteString(" ")
		}
		ruler.WriteString(fmt.Sprintf("%-*d", stepW, s+1))
	}
	lines = append(lines, sMuted.Render(trunc(ruler.String(), w)))

	// Playhead step, if a clip using this pattern is under the playhead.
	headStep := -1
	head := m.headTick()
	for _, c := range tr.Clips {
		if c.Pattern == d.pattern && head >= c.Start && head < c.Start+c.Length && p.Len > 0 {
			headStep = int(((head - c.Start) % p.Len) / seq.Sixteenth)
		}
	}

	var pieces [inst.NumPieces]bool
	if tr.Kit != nil {
		for i, pc := range tr.Kit.Pieces() {
			pieces[i] = pc.Mute
		}
	}
	for pc := inst.Piece(0); pc < inst.NumPieces; pc++ {
		label := fmt.Sprintf("%-10s", inst.PieceInfo[pc].Label)
		ls := sText
		if pc == d.row && m.focus == focusEditor {
			ls = sSel
		}
		ms := sMuted.Render("M")
		if pieces[pc] {
			ms = sHead.Render("M")
			ls = sMuted
		}
		var b strings.Builder
		b.WriteString(ls.Render(label) + " " + ms + " ")
		for s := d.scroll; s < min(n, d.scroll+vis); s++ {
			if s%4 == 0 && s > d.scroll {
				b.WriteString(" ")
			}
			cell, st := "··", sMuted
			if i := stepNote(p, pc, s); i >= 0 {
				g := velGlyph(p.Notes[i].Vel)
				cell, st = g+g, on
				if pieces[pc] {
					st = sMuted
				}
			} else if s == headStep {
				cell, st = "▁▁", sHead
			}
			if pc == d.row && s == d.step && m.focus == focusEditor {
				st = sSel
			}
			b.WriteString(st.Render(cell) + " ")
		}
		lines = append(lines, pad(b.String(), w))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}
