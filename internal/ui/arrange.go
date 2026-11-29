package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/1xxalexx1/shed/internal/seq"
)

func log10(x float64) float64 { return math.Log10(x) }

// arrange renders the arrange view body (inside the border) with h rows.
func (m Model) arrange(h int) string {
	tw := m.timelineW()
	bar := int64(seq.PPQ * m.proj.TimeSig[0])
	head := m.headTick()
	headCell := -1
	if head >= m.scroll {
		headCell = int((head - m.scroll) / m.zoom)
	}

	var rows []string
	// Ruler
	var ruler strings.Builder
	free := 0 // first cell after the last label plus a gap
	for c := 0; c < tw; {
		t := m.scroll + int64(c)*m.zoom
		if t%bar == 0 && c >= free {
			label := fmt.Sprintf("%d", t/bar+1)
			ruler.WriteString(label)
			c += len(label)
			free = c + 1
			continue
		}
		if t%seq.PPQ == 0 {
			ruler.WriteString("·")
		} else {
			ruler.WriteString(" ")
		}
		c++
	}
	// Markers write their names over the ruler.
	rr := []rune(trunc(ruler.String(), tw))
	isMark := make([]bool, len(rr))
	for _, mk := range m.proj.Markers {
		c := int((mk.Tick - m.scroll) / m.zoom)
		if mk.Tick < m.scroll || c >= len(rr) {
			continue
		}
		for j, ch := range []rune("▼" + mk.Name) {
			if c+j >= len(rr) {
				break
			}
			rr[c+j], isMark[c+j] = ch, true
		}
	}
	// The loop region shows on the ruler while the loop is on.
	var rb strings.Builder
	lp := m.proj.Loop
	for c, ch := range rr {
		t := m.scroll + int64(c)*m.zoom
		st := sMuted
		if isMark[c] {
			st = sAccent
		} else if lp.Enabled && t >= lp.Start && t < lp.End {
			st = sLoop
			if ch == ' ' {
				ch = '─'
			}
		}
		rb.WriteString(st.Render(string(ch)))
	}
	rows = append(rows, sTitle.Render(pad("TRACKS", listW))+sMuted.Render("│")+rb.String())

	// Show a window of tracks that keeps the selection visible.
	first := max(0, m.sel-(h-2-m.laneRows()))
	for i, t := range m.proj.Tracks {
		if i < first || len(rows) >= h {
			continue
		}
		tc := trackColors[i%len(trackColors)]
		name := fmt.Sprintf("%d %-9s", i+1, trunc(t.Name, 9))
		ms := sMuted.Render("M")
		if t.Mute {
			ms = sHead.Render("M")
		}
		ss := sMuted.Render("S")
		if t.Solo {
			ss = sPlay.Render("S")
		}
		var mtr float32
		if i < len(m.meters) {
			mtr = m.meters[i]
		}
		label := lipgloss.NewStyle().Foreground(tc).Render(name)
		if i == m.sel {
			label = sSel.Render(name)
		}
		left := label + " " + ms + " " + ss + " " + meter(mtr, 6)

		raw := make([]string, tw)
		sty := make([]lipgloss.Style, tw)
		for c := range raw {
			raw[c], sty[c] = " ", sMuted
			if (m.scroll+int64(c)*m.zoom)%bar == 0 {
				raw[c] = "┊"
			}
		}
		clipStyle := lipgloss.NewStyle().Background(tc).Foreground(cPlank)
		for _, cl := range t.Clips {
			a := (cl.Start - m.scroll) / m.zoom
			b := (cl.Start + cl.Length - m.scroll + m.zoom - 1) / m.zoom
			label := []rune("[" + cl.Pattern)
			if cl.Audio != "" {
				label = []rune("[" + strings.TrimSuffix(filepath.Base(cl.Audio), filepath.Ext(cl.Audio)) + " ")
			}
			for c := max(a, 0); c < min(b, int64(tw)); c++ {
				ch := " "
				if k := c - a; k < int64(len(label)) {
					ch = string(label[k])
				} else if cl.Audio != "" {
					ch = m.waveCell(cl, m.scroll+c*m.zoom)
				}
				raw[c], sty[c] = ch, clipStyle
			}
		}
		if headCell >= 0 && headCell < tw {
			if raw[headCell] == " " || raw[headCell] == "┊" {
				raw[headCell], sty[headCell] = "│", sHead
			} else {
				sty[headCell] = sHeadOnClip
			}
		}
		if i == m.sel && m.focus == focusArrange && m.acur >= m.scroll {
			if c := int((m.acur - m.scroll) / m.zoom); c < tw {
				sty[c] = sSel
				if raw[c] == " " || raw[c] == "┊" || raw[c] == "│" {
					raw[c] = "▏"
				}
			}
		}
		cells := make([]string, tw)
		for c := range cells {
			cells[c] = sty[c].Render(raw[c])
		}
		rows = append(rows, left+sMuted.Render("│")+strings.Join(cells, ""))
		if i == m.sel && m.lane.on && len(rows) < h {
			rows = append(rows, m.laneRow(i, tw))
		}
	}
	card := quickStart()
	if m.edKind != edNone || h-len(rows) < len(card)+2 || tw < 60 {
		card = nil
	}
	gapTop := len(rows) + 1
	for len(rows) < h {
		line := ""
		if k := len(rows) - gapTop; k >= 0 && k < len(card) {
			line = ansi.Truncate("  "+card[k], tw, "")
		}
		rows = append(rows, strings.Repeat(" ", listW)+sMuted.Render("│")+line)
	}
	return strings.Join(rows[:h], "\n")
}

// quickStart fills the empty space under the tracks until an editor opens.
func quickStart() []string {
	k := [][2]string{
		{"space", "play / stop"},
		{"j k  h l", "pick a track, move the cursor along it"},
		{"enter", "open the clip under the cursor (piano roll or drum grid)"},
		{"i", "play notes on your computer keyboard: a s d f g h j k"},
		{"I", "instrument panel: shape the sound, p for presets"},
		{"M", "mixer: volume, pan, effects"},
		{"N", "add a track: synths, drums, sampler, audio"},
		{"R", "record what you play, after a one-bar count-in"},
		{"ctrl+p", "every action, searchable"},
		{"?", "every key"},
	}
	out := []string{sAccent.Render("Getting started") + sMuted.Render("   new here? type ") + sKey.Render(":tutorial") + sMuted.Render(" and press enter for a guided tour")}
	for _, r := range k {
		out = append(out, sKey.Render(pad(r[0], 10))+sMuted.Render(r[1]))
	}
	return out
}

func pad(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func trunc(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		return string(r[:w])
	}
	return s
}
