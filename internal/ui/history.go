package ui

import (
	"reflect"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

const maxUndo = 200

// masterKey indexes the master chain in Model.fxKinds.
const masterKey = "master"

// history keeps whole-project snapshots. Projects are small, and snapshots
// can't miss a change the way per-command undo can.
type history struct {
	undo, redo []*project.Project
}

func (h *history) push(p *project.Project) {
	h.undo = append(h.undo, p)
	if len(h.undo) > maxUndo {
		h.undo = append(h.undo[:0:0], h.undo[len(h.undo)-maxUndo:]...)
	}
	h.redo = nil
}

func (m *Model) undo() {
	if len(m.hist.undo) == 0 {
		m.status = "Nothing to undo."
		return
	}
	prev := m.hist.undo[len(m.hist.undo)-1]
	m.hist.undo = m.hist.undo[:len(m.hist.undo)-1]
	m.hist.redo = append(m.hist.redo, m.proj)
	m.restore(prev)
	m.status = "Undone."
}

func (m *Model) redo() {
	if len(m.hist.redo) == 0 {
		m.status = "Nothing to redo."
		return
	}
	next := m.hist.redo[len(m.hist.redo)-1]
	m.hist.redo = m.hist.redo[:len(m.hist.redo)-1]
	m.hist.undo = append(m.hist.undo, m.proj)
	m.restore(next)
	m.status = "Redone."
}

// restore swaps in a snapshot and brings the engine and UI state in line.
func (m *Model) restore(p *project.Project) {
	m.proj = p
	m.dirty = true
	m.syncEngine()
	m.sel = min(m.sel, max(0, len(p.Tracks)-1))
	m.mix.strip = min(m.mix.strip, len(p.Tracks))
	if m.mix.mode == mixFx && m.mix.row-mxFx0 >= len(*m.effectsOf(m.mix.strip)) {
		m.mix.mode = mixStrips
	}
	if m.edKind == edRoll || m.edKind == edDrums {
		et, name := m.roll.track, m.roll.pattern
		if m.edKind == edDrums {
			et, name = m.drum.track, m.drum.pattern
		}
		if et >= len(p.Tracks) || p.Patterns[name] == nil {
			m.edKind, m.focus = edNone, focusArrange
		}
	}
}

func instMatches(in inst.Instrument, name string) bool {
	switch in.(type) {
	case *inst.Pluck:
		return name == "pluck"
	case *inst.Pad:
		return name == "pad"
	case *inst.FM:
		return name == "fm"
	case *inst.Wave:
		return name == "wave"
	case *inst.Kit:
		return name == "kit"
	case *inst.Sampler:
		return name == "sampler"
	case inst.None:
		return name == "none"
	}
	return false
}

// trackUpdate is everything the engine needs to mirror one project track.
type trackUpdate struct {
	tr         *engine.Track
	ev         []seq.Event
	gain, pan  float64
	mute, solo bool
	params     any          // runtime instrument params, see project.Track.RuntimeParams
	sample     *inst.Sample // sampler tracks: the sample to play
	audio      []engine.AudioClip
	volAuto    []engine.AutoPoint
	panAuto    []engine.AutoPoint
	fx         fxSync
}

// fxSync mirrors one insert chain: matching chains get new params in place
// (tails survive); changed chains are swapped for freshly built ones.
type fxSync struct {
	replace bool
	chain   []fx.Effect // used when replace is set
	params  [][]float64 // otherwise: SetParams per slot
}

func kindsOf(es []project.Effect) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Type
	}
	return out
}

// fxSyncFor compares the wanted chain with what the UI last sent for key
// (an *engine.Track, or masterKey for the master chain).
func (m *Model) fxSyncFor(key any, want []project.Effect) fxSync {
	if !reflect.DeepEqual(m.fxKinds[key], kindsOf(want)) && !(len(m.fxKinds[key]) == 0 && len(want) == 0) {
		effs, err := project.BuildEffects(want, m.timing.SampleRate, m.proj.BPM)
		if err != nil {
			m.status = "Couldn't rebuild effects: " + err.Error()
			return fxSync{params: nil}
		}
		m.fxKinds[key] = kindsOf(want)
		return fxSync{replace: true, chain: effs}
	}
	ps := make([][]float64, len(want))
	for i, e := range want {
		if v, _, err := e.Values(); err == nil {
			ps[i] = v
		}
	}
	return fxSync{params: ps}
}

func (f *fxSync) apply(chain *[]fx.Effect) {
	if f.replace {
		*chain = f.chain
		return
	}
	for i, v := range f.params {
		if v != nil && i < len(*chain) {
			(*chain)[i].SetParams(v)
		}
	}
}

func (m *Model) trackUpdate(i int) trackUpdate {
	t := m.proj.Tracks[i]
	u := trackUpdate{tr: m.song.Tracks[i], ev: m.proj.CompileTrack(i),
		gain: dsp.DbToGain(t.VolumeDB), pan: t.Pan, mute: t.Mute, solo: t.Solo}
	u.fx = m.fxSyncFor(u.tr, t.Effects)
	if rp, err := t.RuntimeParams(); err == nil {
		u.params = rp
	}
	if t.Sampler != nil {
		u.sample = m.proj.Samples[t.Sampler.File]
	}
	u.audio = m.proj.AudioClips(i)
	u.volAuto, u.panAuto = m.proj.AutomationOf(i)
	return u
}

func (u *trackUpdate) apply(e *engine.Engine) {
	e.SetEvents(u.tr, u.ev)
	e.SetAudio(u.tr, u.audio)
	e.SetAutomation(u.tr, u.volAuto, u.panAuto)
	u.tr.Gain, u.tr.Pan, u.tr.Mute, u.tr.Solo = u.gain, u.pan, u.mute, u.solo
	u.fx.apply(&u.tr.Inserts)
	if u.params != nil {
		inst.ApplyParams(u.tr.Inst, u.params)
	}
	if s, ok := u.tr.Inst.(*inst.Sampler); ok {
		s.AllOff()
		s.S = u.sample
	}
}

// syncEngine makes the live engine match the whole project.
func (m *Model) syncEngine() {
	p := m.proj
	if p.BPM != m.timing.BPM {
		m.timing = seq.Timing{BPM: p.BPM, SampleRate: m.timing.SampleRate}
		t := m.timing
		m.send(func(e *engine.Engine) { e.SetTiming(t) })
	}
	same := len(p.Tracks) == len(m.song.Tracks)
	for i := 0; same && i < len(p.Tracks); i++ {
		same = instMatches(m.song.Tracks[i].Inst, p.Tracks[i].Inst)
	}
	if !same {
		tracks := make([]*engine.Track, 0, len(p.Tracks))
		for i := range p.Tracks {
			if i < len(m.song.Tracks) && instMatches(m.song.Tracks[i].Inst, p.Tracks[i].Inst) {
				tracks = append(tracks, m.song.Tracks[i])
				continue
			}
			in, err := p.NewInstrument(&p.Tracks[i], m.timing.SampleRate)
			if err != nil {
				m.status = "Couldn't rebuild track: " + err.Error()
				return
			}
			tracks = append(tracks, engine.NewTrack(in, nil))
		}
		m.rebuildSong(tracks)
	}
	ups := make([]trackUpdate, len(p.Tracks))
	for i := range p.Tracks {
		ups[i] = m.trackUpdate(i)
	}
	song, loop, master, beats := m.song, p.Loop, dsp.DbToGain(p.MasterDB), p.TimeSig[0]
	mfx := m.fxSyncFor(masterKey, p.MasterEffects)
	m.send(func(e *engine.Engine) {
		for i := range ups {
			ups[i].apply(e)
		}
		song.Loop, song.LoopStart, song.LoopEnd, song.Master = loop.Enabled, loop.Start, loop.End, master
		song.Beats = beats
		mfx.apply(&song.MasterInserts)
	})
}
