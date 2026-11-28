package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
)

// braille draws ys (each -1..1) as a w×h-cell braille plot; each cell is a
// 2×4 dot grid.
func braille(ys []float32, w, h int) []string {
	dots := make([][]uint8, h)
	for i := range dots {
		dots[i] = make([]uint8, w)
	}
	// Bit for (column 0|1, row 0..3) within a braille cell.
	bit := [2][4]uint8{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	set := func(x, y int) {
		if x < 0 || y < 0 || x >= w*2 || y >= h*4 {
			return
		}
		dots[y/4][x/2] |= bit[x%2][y%4]
	}
	H := h*4 - 1
	toY := func(v float32) int { return int((1-(v+1)/2)*float32(H) + 0.5) }
	prev := -1
	for x := 0; x < w*2; x++ {
		y := toY(ys[x*len(ys)/(w*2)])
		if prev < 0 {
			prev = y
		}
		// Join to the previous column so steep edges stay connected.
		lo, hi := min(prev, y), max(prev, y)
		for yy := lo; yy <= hi; yy++ {
			set(x, yy)
		}
		prev = y
	}
	out := make([]string, h)
	for r := range dots {
		var b strings.Builder
		for _, d := range dots[r] {
			b.WriteRune(rune(0x2800 + int(d)))
		}
		out[r] = b.String()
	}
	return out
}

// waveSide is the wavetable synth's side panel: both oscillators' current
// frames and the active modulation routes.
func waveSide(t *project.Track, track, w, h int) []string {
	wp := t.Wave
	tabs := inst.Wavetables()
	col := lipgloss.NewStyle().Foreground(trackColors[track%len(trackColors)])
	var lines []string
	scopeH := max(2, min(4, (h-4)/3))
	for i, o := range wp.Osc {
		if len(lines) >= h {
			break
		}
		state := fmt.Sprintf("%s %.2f", o.Table, o.Position)
		if o.Warp != "off" {
			state += fmt.Sprintf(" · %s %.2f", o.Warp, o.WarpAmount)
		}
		if !o.On {
			state = "off"
		}
		lines = append(lines, sTitle.Render(fmt.Sprintf("Osc %d ", i+1))+sMuted.Render(trunc(state, w-6)))
		ti := 0
		for k, n := range inst.WavetableNames {
			if n == o.Table {
				ti = k
			}
		}
		frame := int(o.Position*float64(31) + 0.5)
		ys := tabs[ti].Frame(min(31, max(0, frame)))
		st := col
		if !o.On {
			st = sMuted
		}
		for _, l := range braille(ys, w, scopeH) {
			lines = append(lines, st.Render(l))
		}
	}
	lines = append(lines, sTitle.Render("Mod matrix"))
	n := 0
	for _, m := range wp.Mod {
		if m.Source == "none" || m.Dest == "none" || m.Amount == 0 {
			continue
		}
		n++
		lines = append(lines, sText.Render(trunc(fmt.Sprintf("%-8s → %-11s %+.2f", m.Source, m.Dest, m.Amount), w)))
	}
	if n == 0 {
		lines = append(lines, sMuted.Render("no routes: set a Mod slot's source and destination"))
	}
	for i := range lines {
		lines[i] = pad(lines[i], w)
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return lines[:h]
}
