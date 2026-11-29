package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
)

type instPanel struct {
	track   int
	param   int
	scroll  int
	presets bool
	preset  int
}

func (m *Model) openInstPanel() {
	if len(m.proj.Tracks) == 0 {
		return
	}
	if m.ip.track != m.sel {
		m.ip = instPanel{track: m.sel}
	}
	m.ip.presets = false
	m.edKind, m.focus = edInst, focusEditor
}

// loadSample imports a WAV into the selected sampler track (:sample PATH).
func (m *Model) loadSample(path string) {
	if len(m.proj.Tracks) == 0 {
		return
	}
	ti := m.sel
	t := &m.proj.Tracks[ti]
	if t.Type == "audio" {
		m.placeAudio(path)
		return
	}
	if t.Type != "sampler" {
		m.status = "Select a sampler or audio track first (:track add sampler|audio)."
		return
	}
	rel, err := m.proj.ImportSample(m.dir, expandHome(path))
	if err != nil {
		m.status = "Couldn't load sample: " + err.Error()
		return
	}
	t.Sampler.File = rel
	smp := m.proj.Samples[rel]
	if sp, ok := m.song.Tracks[ti].Inst.(*inst.Sampler); ok {
		m.send(func(*engine.Engine) {
			sp.AllOff()
			sp.S = smp
		})
	}
	m.dirty = true
	m.status = fmt.Sprintf("Loaded %s into %s.", rel, t.Name)
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// pushInst sends the track's current instrument params to the engine.
func (m *Model) pushInst(ti int) {
	rp, err := m.proj.Tracks[ti].RuntimeParams()
	if err != nil {
		m.status = err.Error()
		return
	}
	tr := m.song.Tracks[ti]
	m.send(func(*engine.Engine) { inst.ApplyParams(tr.Inst, rp) })
	m.dirty = true
}

// setInstrument swaps a synth track's instrument (:inst NAME).
func (m *Model) setInstrument(name string) {
	if len(m.proj.Tracks) == 0 {
		return
	}
	ti := m.sel
	t := &m.proj.Tracks[ti]
	if err := t.SetInstrument(name); err != nil {
		m.status = err.Error()
		return
	}
	in, err := m.proj.NewInstrument(t, m.timing.SampleRate)
	if err != nil {
		m.status = err.Error()
		return
	}
	tr := m.song.Tracks[ti]
	m.send(func(*engine.Engine) {
		tr.Inst.AllOff()
		tr.Inst = in
	})
	m.ip = instPanel{track: ti}
	m.dirty = true
	m.status = fmt.Sprintf("%s now plays %s.", t.Name, name)
}

func (m *Model) instKey(k string) (tea.Cmd, bool) {
	x := &m.ip
	if x.track >= len(m.proj.Tracks) {
		m.edKind, m.focus = edNone, focusArrange
		return nil, true
	}
	t := &m.proj.Tracks[x.track]
	if x.presets {
		pre := project.Presets(t.Inst)
		switch k {
		case "up", "k":
			x.preset = max(0, x.preset-1)
		case "down", "j":
			x.preset = min(len(pre)-1, x.preset+1)
		case "p", "esc":
			x.presets = false
		case "enter":
			if x.preset < len(pre) {
				pre[x.preset].Apply(t)
				t.Preset = pre[x.preset].Name
				m.pushInst(x.track)
				m.status = "Preset " + pre[x.preset].Name + "."
				x.presets = false
			}
		default:
			return nil, false
		}
		return nil, true
	}
	ps := t.Params()
	step := 0.0
	switch k {
	case "up", "k":
		x.param = max(0, x.param-1)
	case "down", "j":
		x.param = min(len(ps)-1, x.param+1)
	case "[", "left", "h":
		step = -1
	case "]", "right", "l":
		step = 1
	case "{", "H":
		step = -10
	case "}", "L":
		step = 10
	case "p":
		x.presets, x.preset = true, 0
	case "a", "enter":
		pitch := 60
		if t.Type == "drums" {
			pitch = inst.PieceInfo[inst.Kick].Note
			if g := ps[x.param].Group; g != "Kit" {
				for i, pi := range inst.PieceInfo {
					if pi.Label == g {
						pitch = inst.PieceInfo[i].Note
					}
				}
			}
		}
		return m.audition(x.track, pitch), true
	default:
		return nil, false
	}
	if step != 0 && x.param < len(ps) {
		p := ps[x.param]
		st := p.Step
		if st <= 0 {
			st = (p.Max - p.Min) / 100
		}
		v := p.Clamp(math.Round((p.Get()+step*st)/st) * st)
		p.Set(v)
		m.pushInst(x.track)
	}
	return nil, true
}

func (m *Model) instView(w, h int) string {
	x := &m.ip
	if x.track >= len(m.proj.Tracks) {
		return strings.Repeat(" ", w)
	}
	t := &m.proj.Tracks[x.track]
	desc := t.Inst
	if t.Type == "audio" {
		desc = "audio track: no instrument. R records, :sample FILE.wav places a WAV"
	}
	if t.Sampler != nil {
		desc = "sampler: " + t.Sampler.File
		if t.Sampler.File == "" {
			desc = "sampler: no sample, use :sample FILE.wav"
		} else if m.proj.Samples[t.Sampler.File] == nil {
			desc += " (missing)"
		}
	}
	lines := []string{pad(sTitle.Render("Instrument")+sMuted.Render(fmt.Sprintf(" — %s (%s)   j/k param · h/l adjust · H/L ×10 · p presets · a audition", t.Name, desc)), w)}
	rows := h - 1
	// Wavetable tracks get a scope and mod overview on the right.
	lw := w
	var side []string
	if t.Wave != nil && w >= 110 {
		sw := min(48, w-76)
		lw = w - sw - 1
		side = waveSide(t, x.track, sw, rows)
	}
	if x.presets {
		lines[0] = pad(sTitle.Render("Presets")+sMuted.Render(fmt.Sprintf(" — %s   enter load · esc back", t.Inst)), w)
		for i, pr := range project.Presets(t.Inst) {
			st := sText
			if i == x.preset {
				st = sSel
			}
			lines = append(lines, pad("  "+st.Render(pad(pr.Name, 20)), lw))
		}
	} else {
		ps := t.Params()
		if x.param < x.scroll {
			x.scroll = x.param
		} else if x.param >= x.scroll+rows {
			x.scroll = x.param - rows + 1
		}
		barW := max(10, min(36, lw-50))
		for i := x.scroll; i < len(ps) && i < x.scroll+rows; i++ {
			p := ps[i]
			v := p.Get()
			frac := 0.0
			if p.Max > p.Min {
				frac = (v - p.Min) / (p.Max - p.Min)
			}
			fill := min(barW, max(0, int(frac*float64(barW)+0.5)))
			bar := sAccent.Render(strings.Repeat("█", fill)) + sMuted.Render(strings.Repeat("░", barW-fill))
			lab := sText
			if i == x.param && m.focus == focusEditor {
				lab = sSel
			}
			group := ""
			if i == 0 || ps[i-1].Group != p.Group {
				group = p.Group
			}
			lines = append(lines, pad("  "+sMuted.Render(pad(trunc(group, 9), 9))+" "+lab.Render(pad(trunc(p.Label, 18), 18))+" "+bar+" "+sText.Render(p.Format(v)), lw))
		}
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", lw))
	}
	if side != nil {
		for i := 1; i < h; i++ {
			lines[i] = pad(lines[i], lw) + " " + side[i-1]
		}
	}
	return strings.Join(lines[:h], "\n")
}
