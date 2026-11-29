package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/project"
)

// Mixer rows.
const (
	mxVol = iota
	mxPan
	mxMute
	mxSolo
	mxFx0  // first of fx.MaxInserts slots
	mxRows = mxFx0 + fx.MaxInserts
)

const stripW = 18

type mixMode int

const (
	mixStrips mixMode = iota
	mixPick           // choosing an effect type for a slot
	mixFx             // editing an effect's params
)

type mixer struct {
	strip int // track index; len(tracks) is the master
	row   int
	mode  mixMode
	pick  int
	param int
}

func (m *Model) isMaster(strip int) bool { return strip >= len(m.proj.Tracks) }

func (m *Model) effectsOf(strip int) *[]project.Effect {
	if m.isMaster(strip) {
		return &m.proj.MasterEffects
	}
	return &m.proj.Tracks[strip].Effects
}

// pushChain rebuilds a strip's live effect chain after a structural change.
func (m *Model) pushChain(strip int) {
	es := *m.effectsOf(strip)
	effs, err := project.BuildEffects(es, m.timing.SampleRate, m.proj.BPM)
	if err != nil {
		m.status = "Couldn't build effects: " + err.Error()
		return
	}
	if m.isMaster(strip) {
		song := m.song
		m.fxKinds[masterKey] = kindsOf(es)
		m.send(func(*engine.Engine) { song.MasterInserts = effs })
		return
	}
	tr := m.song.Tracks[strip]
	m.fxKinds[tr] = kindsOf(es)
	m.send(func(*engine.Engine) { tr.Inserts = effs })
}

// pushParams updates one live effect's params in place.
func (m *Model) pushParams(strip, slot int) {
	e := (*m.effectsOf(strip))[slot]
	v, _, err := e.Values()
	if err != nil {
		m.status = err.Error()
		return
	}
	if m.isMaster(strip) {
		song := m.song
		m.send(func(*engine.Engine) {
			if slot < len(song.MasterInserts) {
				song.MasterInserts[slot].SetParams(v)
			}
		})
		return
	}
	tr := m.song.Tracks[strip]
	m.send(func(*engine.Engine) {
		if slot < len(tr.Inserts) {
			tr.Inserts[slot].SetParams(v)
		}
	})
}

func (m *Model) pushLevels(strip int) {
	if m.isMaster(strip) {
		song, g := m.song, dsp.DbToGain(m.proj.MasterDB)
		m.send(func(*engine.Engine) { song.Master = g })
		return
	}
	t := m.proj.Tracks[strip]
	tr, g, pan, mu, so := m.song.Tracks[strip], dsp.DbToGain(t.VolumeDB), t.Pan, t.Mute, t.Solo
	m.send(func(*engine.Engine) { tr.Gain, tr.Pan, tr.Mute, tr.Solo = g, pan, mu, so })
}

func (m *Model) openMixer() {
	m.edKind, m.focus = edMixer, focusEditor
	m.mix.strip = min(m.sel, len(m.proj.Tracks))
	m.mix.mode = mixStrips
}

func fmtPan(p float64) string {
	switch {
	case math.Abs(p) < 0.005:
		return "C"
	case p < 0:
		return fmt.Sprintf("L%.0f", -p*100)
	}
	return fmt.Sprintf("R%.0f", p*100)
}

func fmtDB(db float64) string {
	if db <= -60 {
		return "-inf dB"
	}
	return fmt.Sprintf("%+.1f dB", db)
}

func (m *Model) mixKey(k string) bool {
	x := &m.mix
	switch x.mode {
	case mixPick:
		return m.pickKey(k)
	case mixFx:
		return m.fxKey(k)
	}
	nStrips := len(m.proj.Tracks) + 1
	master := m.isMaster(x.strip)
	step := 0.0
	switch k {
	case "left", "h":
		x.strip = max(0, x.strip-1)
	case "right", "l":
		x.strip = min(nStrips-1, x.strip+1)
	case "up", "k":
		x.row = max(0, x.row-1)
	case "down", "j":
		x.row = min(mxRows-1, x.row+1)
	case "[":
		step = -1
	case "]":
		step = 1
	case "{":
		step = -6
	case "}":
		step = 6
	case "enter":
		if x.row >= mxFx0 {
			slot := x.row - mxFx0
			es := *m.effectsOf(x.strip)
			if slot < len(es) {
				x.mode, x.param = mixFx, 0
			} else {
				x.mode, x.pick = mixPick, 0
			}
		} else if x.row == mxMute || x.row == mxSolo {
			m.mixToggle()
		}
	case "m":
		if !master {
			x.row = mxMute
			m.mixToggle()
		}
	case "s":
		if !master {
			x.row = mxSolo
			m.mixToggle()
		}
	case "x", "delete", "backspace":
		if x.row >= mxFx0 {
			slot := x.row - mxFx0
			es := m.effectsOf(x.strip)
			if slot < len(*es) {
				*es = append((*es)[:slot:slot], (*es)[slot+1:]...)
				m.pushChain(x.strip)
				m.dirty = true
			}
		}
	default:
		return false
	}
	if master && (x.row == mxPan || x.row == mxMute || x.row == mxSolo) {
		// The master strip has no pan/mute/solo; skip over them.
		if k == "up" || k == "k" {
			x.row = mxVol
		} else {
			x.row = mxFx0
		}
	}
	if step != 0 {
		m.mixAdjust(step)
	}
	return true
}

func (m *Model) mixToggle() {
	x := &m.mix
	if m.isMaster(x.strip) {
		return
	}
	t := &m.proj.Tracks[x.strip]
	if x.row == mxMute {
		t.Mute = !t.Mute
	} else {
		t.Solo = !t.Solo
	}
	m.pushLevels(x.strip)
	m.dirty = true
}

// mixAdjust nudges volume (0.5 dB per step) or pan (5% per step).
func (m *Model) mixAdjust(step float64) {
	x := &m.mix
	switch x.row {
	case mxVol:
		db := &m.proj.MasterDB
		if !m.isMaster(x.strip) {
			db = &m.proj.Tracks[x.strip].VolumeDB
		}
		*db = math.Round((*db+step*0.5)*2) / 2
		*db = min(6, max(-60, *db))
	case mxPan:
		if m.isMaster(x.strip) {
			return
		}
		p := &m.proj.Tracks[x.strip].Pan
		*p = math.Round((*p+step*0.05)*100) / 100
		*p = min(1, max(-1, *p))
	default:
		return
	}
	m.pushLevels(x.strip)
	m.dirty = true
}

func (m *Model) pickKey(k string) bool {
	x := &m.mix
	types := fx.Types()
	switch k {
	case "up", "k":
		x.pick = max(0, x.pick-1)
	case "down", "j":
		x.pick = min(len(types)-1, x.pick+1)
	case "esc":
		x.mode = mixStrips
	case "enter":
		e, err := project.NewEffect(types[x.pick])
		if err != nil {
			m.status = err.Error()
			return true
		}
		es := m.effectsOf(x.strip)
		*es = append(*es, e)
		x.row = mxFx0 + len(*es) - 1
		m.pushChain(x.strip)
		m.dirty = true
		x.mode, x.param = mixFx, 0
	default:
		return k != "q" && k != " " && k != ":" && k != "ctrl+s" && k != "tab"
	}
	return true
}

func (m *Model) fxKey(k string) bool {
	x := &m.mix
	slot := x.row - mxFx0
	es := *m.effectsOf(x.strip)
	if slot < 0 || slot >= len(es) {
		x.mode = mixStrips
		return true
	}
	e := es[slot]
	spec, _ := fx.Lookup(e.Type)
	step := 0.0
	switch k {
	case "up", "k":
		x.param = max(0, x.param-1)
	case "down", "j":
		x.param = min(len(spec.Params)-1, x.param+1)
	case "esc", "enter":
		x.mode = mixStrips
	case "[", "left", "h":
		step = -1
	case "]", "right", "l":
		step = 1
	case "{", "H":
		step = -10
	case "}", "L":
		step = 10
	case "0":
		p := spec.Params[x.param]
		e.Params[p.Name] = p.Default
		m.pushParams(x.strip, slot)
		m.dirty = true
	default:
		return false
	}
	if step != 0 {
		p := spec.Params[x.param]
		v, ok := e.Params[p.Name]
		if !ok {
			v = p.Default
		}
		st := p.Step
		if st <= 0 {
			st = (p.Max - p.Min) / 100
		}
		v = p.Clamp(math.Round((v+step*st)/st) * st)
		e.Params[p.Name] = v
		m.pushParams(x.strip, slot)
		m.dirty = true
	}
	return true
}

// ---- view ---------------------------------------------------------------

func (m *Model) mixView(w, h int) string {
	switch m.mix.mode {
	case mixPick:
		return m.pickView(w, h)
	case mixFx:
		return m.fxView(w, h)
	}
	x := &m.mix
	n := len(m.proj.Tracks)
	// Track strips scroll; the master strip is pinned on the right.
	vis := max(1, (w-stripW-1)/stripW)
	first := 0
	if x.strip < n && x.strip >= vis {
		first = x.strip - vis + 1
	}
	cols := []string{}
	for i := first; i < n && i < first+vis; i++ {
		cols = append(cols, m.stripView(i, h))
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, cols...)
	gap := w - lipgloss.Width(body) - stripW
	sep := strings.TrimSuffix(strings.Repeat(sMuted.Render("│")+"\n", h), "\n")
	out := lipgloss.JoinHorizontal(lipgloss.Top, body, lipgloss.PlaceHorizontal(max(1, gap-1), lipgloss.Left, ""), sep, m.stripView(n, h))
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = pad(lines[i], w)
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (m *Model) stripView(i, h int) string {
	x := &m.mix
	master := m.isMaster(i)
	var name string
	var db, pan float64
	var mute, solo bool
	var effs []project.Effect
	var peak float32
	nameSt := sTitle
	if master {
		name, db, effs, peak = "Master", m.proj.MasterDB, m.proj.MasterEffects, m.master
	} else {
		t := m.proj.Tracks[i]
		name, db, pan, mute, solo, effs = t.Name, t.VolumeDB, t.Pan, t.Mute, t.Solo, t.Effects
		nameSt = lipgloss.NewStyle().Foreground(trackColors[i%len(trackColors)]).Bold(true)
		if i < len(m.meters) {
			peak = m.meters[i]
		}
	}
	cell := func(row int, s string) string {
		st := sText
		if x.strip == i && x.row == row && m.focus == focusEditor {
			st = sSel
		}
		return st.Render(pad(trunc(s, stripW-2), stripW-2))
	}
	lines := []string{
		nameSt.Render(pad(trunc(name, stripW-2), stripW-2)),
		meter(peak, stripW-2),
		cell(mxVol, "Vol "+fmtDB(db)),
	}
	if master {
		lines = append(lines, "", "", "")
	} else {
		ms, ss := "off", "off"
		if mute {
			ms = "MUTED"
		}
		if solo {
			ss = "SOLO"
		}
		lines = append(lines, cell(mxPan, "Pan "+fmtPan(pan)), cell(mxMute, "Mute "+ms), cell(mxSolo, "Solo "+ss))
	}
	for s := 0; s < fx.MaxInserts; s++ {
		txt := fmt.Sprintf("%d ·", s+1)
		if s == len(effs) {
			txt = fmt.Sprintf("%d + add effect", s+1)
		}
		if s < len(effs) {
			spec, _ := fx.Lookup(effs[s].Type)
			txt = fmt.Sprintf("%d %s", s+1, spec.Label)
		}
		lines = append(lines, cell(mxFx0+s, txt))
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for k := range lines {
		lines[k] = " " + pad(lines[k], stripW-2) + " "
	}
	return strings.Join(lines[:h], "\n")
}

func (m *Model) pickView(w, h int) string {
	x := &m.mix
	lines := []string{pad(sTitle.Render("Add effect")+sMuted.Render(fmt.Sprintf(" — %s slot %d   enter add · esc cancel", m.stripName(x.strip), m.pickSlot())), w)}
	for i, t := range fx.Types() {
		spec, _ := fx.Lookup(t)
		st := sText
		if i == x.pick {
			st = sSel
		}
		lines = append(lines, pad("  "+st.Render(pad(spec.Label, 16))+sMuted.Render(fxBlurb[t]), w))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

// fxBlurb says what each effect is for, in the effect picker.
var fxBlurb = map[string]string{
	"eq3":    "3-band EQ: more or less bass, mids, treble",
	"comp":   "compressor: evens out loud and quiet, adds punch",
	"drive":  "saturation and distortion: grit, warmth, fuzz",
	"filter": "low/high/band-pass sweep, with an LFO for wobble",
	"chorus": "thickens and widens: pads, keys, clean leads",
	"delay":  "echoes in time with the song, optional ping-pong",
	"reverb": "room and hall space; put it on pads and leads",
}

func (m *Model) stripName(i int) string {
	if m.isMaster(i) {
		return "Master"
	}
	return m.proj.Tracks[i].Name
}

func (m *Model) fxView(w, h int) string {
	x := &m.mix
	slot := x.row - mxFx0
	es := *m.effectsOf(x.strip)
	if slot < 0 || slot >= len(es) {
		return strings.Repeat(" ", w)
	}
	e := es[slot]
	spec, _ := fx.Lookup(e.Type)
	lines := []string{pad(sTitle.Render(spec.Label)+sMuted.Render(fmt.Sprintf(" — %s slot %d   j/k param · h/l adjust · H/L ×10 · 0 default · esc done", m.stripName(x.strip), slot+1)), w)}
	barW := max(10, min(40, w-44))
	for i, p := range spec.Params {
		v, ok := e.Params[p.Name]
		if !ok {
			v = p.Default
		}
		frac := 0.0
		if p.Max > p.Min {
			frac = (v - p.Min) / (p.Max - p.Min)
		}
		fill := int(frac*float64(barW) + 0.5)
		bar := sAccent.Render(strings.Repeat("█", fill)) + sMuted.Render(strings.Repeat("░", barW-fill))
		lab := sText
		if i == x.param {
			lab = sSel
		}
		lines = append(lines, pad("  "+lab.Render(pad(p.Label, 16))+" "+bar+" "+sText.Render(p.Format(v)), w))
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

// pickSlot is the slot a picked effect lands in: the row under the cursor
// if it holds an effect (replacing it), else the first empty one, since
// effects fill their slots in order.
func (m *Model) pickSlot() int {
	row := m.mix.row - mxFx0
	if fx := m.effectsOf(m.mix.strip); fx != nil && row >= len(*fx) {
		return len(*fx) + 1
	}
	return row + 1
}
