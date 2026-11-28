package ui

import (
	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
)

const maxUndo = 200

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
	if m.edKind != edNone {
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
	case *inst.Kit:
		return name == "kit"
	}
	return false
}

// trackUpdate is everything the engine needs to mirror one project track.
type trackUpdate struct {
	tr         *engine.Track
	ev         []seq.Event
	gain, pan  float64
	mute, solo bool
	pluck      *inst.PluckParams
	kit        *inst.KitParams
}

func (m *Model) trackUpdate(i int) trackUpdate {
	t := m.proj.Tracks[i]
	u := trackUpdate{tr: m.song.Tracks[i], ev: m.proj.CompileTrack(i),
		gain: dsp.DbToGain(t.VolumeDB), pan: t.Pan, mute: t.Mute, solo: t.Solo}
	if t.Pluck != nil {
		if pp, err := t.Pluck.Params(); err == nil {
			u.pluck = &pp
		}
	}
	if t.Kit != nil {
		if kp, err := t.Kit.Params(); err == nil {
			u.kit = &kp
		}
	}
	return u
}

func (u *trackUpdate) apply(e *engine.Engine) {
	e.SetEvents(u.tr, u.ev)
	u.tr.Gain, u.tr.Pan, u.tr.Mute, u.tr.Solo = u.gain, u.pan, u.mute, u.solo
	switch in := u.tr.Inst.(type) {
	case *inst.Pluck:
		if u.pluck != nil {
			in.P = *u.pluck
		}
	case *inst.Kit:
		if u.kit != nil {
			in.P = *u.kit
		}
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
			in, err := p.Tracks[i].NewInstrument(m.timing.SampleRate)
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
	song, loop, master := m.song, p.Loop, dsp.DbToGain(p.MasterDB)
	m.send(func(e *engine.Engine) {
		for i := range ups {
			ups[i].apply(e)
		}
		song.Loop, song.LoopStart, song.LoopEnd, song.Master = loop.Enabled, loop.Start, loop.End, master
	})
}
