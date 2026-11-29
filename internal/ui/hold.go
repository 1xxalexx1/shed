package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/seq"
)

// Terminals send no key-release events: holding a key just repeats the
// press. Musical typing tells a held key from taps by the repeat rhythm.
const (
	repeatGap       = 150 * time.Millisecond // auto-repeats come faster than this
	defaultHoldWait = 550 * time.Millisecond // covers the delay before repeating starts
)

// keyHold is one sounding typed note.
type keyHold struct {
	tr          *engine.Track
	ti, pitch   int
	vel         int
	start, last time.Time
	gen         int  // bumps on every press; stale timers check it
	pending     bool // a slow second press: a retap unless fast repeats follow
	repeated    bool // auto-repeat seen, so this is a held note
	pat         string
	tick        int64 // where the note was written in pat (pat != "")
	live        bool  // recorded live: length follows the playhead
	at          int64 // live: song tick the note started at
}

type holdCheckMsg struct {
	pitch, gen int
}

func (m *Model) now() time.Time {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now()
}

func (m *Model) holdWait() time.Duration {
	if m.cfg.KeyRepeatDelay != nil {
		return time.Duration(*m.cfg.KeyRepeatDelay)*time.Millisecond + 50*time.Millisecond
	}
	return defaultHoldWait
}

func holdCheck(d time.Duration, pitch, gen int) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return holdCheckMsg{pitch, gen} })
}

// pressMelodic handles a typed note on a melodic track.
func (m *Model) pressMelodic(ti, pitch int) tea.Cmd {
	if m.holds == nil {
		m.holds = map[int]*keyHold{}
	}
	now := m.now()
	if h := m.holds[pitch]; h != nil && now.Sub(h.last) > m.holdWait() {
		m.releaseHeld(h) // its timer is late; this is a new press
	}
	if h := m.holds[pitch]; h != nil {
		gap := now.Sub(h.last)
		h.last = now
		h.gen++
		m.mergeUndo = true // a repeat belongs to the note it extends
		if gap < repeatGap {
			h.pending, h.repeated = false, true
			m.extendHeld(h)
		} else {
			h.pending = true
		}
		return holdCheck(repeatGap, pitch, h.gen)
	}
	return m.startHeld(ti, pitch, now)
}

func (m *Model) startHeld(ti, pitch int, now time.Time) tea.Cmd {
	if ti >= len(m.song.Tracks) {
		return nil
	}
	h := &keyHold{tr: m.song.Tracks[ti], ti: ti, pitch: pitch, vel: m.typeVel, start: now, last: now, gen: 1}
	switch {
	case m.recLive():
		// Written at once at the quantize length, then stretched if held.
		h.live, h.at = true, m.quantize(m.headTick())
		if pat, local, ok := m.writeNote(h.at, m.recLen(), pitch, m.typeVel); ok {
			h.pat, h.tick = pat, local
		}
	case m.focus == focusEditor && m.edKind == edRoll:
		if at, ok := m.typeIntoRoll(pitch, m.typeVel); ok {
			h.pat, h.tick = m.roll.pattern, at
		}
	}
	tr, vel := h.tr, h.vel
	m.send(func(*engine.Engine) { tr.Inst.NoteOn(pitch, vel) })
	m.holds[pitch] = h
	return holdCheck(m.holdWait(), pitch, h.gen)
}

// extendHeld stretches a step-entered note to how long the key has been
// held, in whole grid cells, and keeps the cursor after it.
func (m *Model) extendHeld(h *keyHold) {
	if h.pat == "" {
		return
	}
	p := m.proj.Patterns[h.pat]
	if p == nil {
		return
	}
	i := noteAt(p, h.tick, h.pitch)
	if i < 0 {
		return
	}
	var g, ticks int64
	if h.live {
		g = m.recLen()
		ticks = m.headTick() - h.at
	} else {
		if m.roll.pattern != h.pat {
			return
		}
		g = m.roll.grid
		held := h.last.Sub(h.start) + repeatGap
		ticks = int64(held.Seconds() * m.timing.BPM / 60 * seq.PPQ)
	}
	n := max(g, (ticks+g-1)/g*g)
	n = min(n, p.Len-h.tick)
	if n != p.Notes[i].Len {
		p.Notes[i].Len = n
		m.patternChanged(h.pat)
		if !h.live {
			m.roll.cur = min(p.Len-g, h.tick+n)
		}
	}
}

// holdChecked runs when a held note's timer fires.
func (m *Model) holdChecked(msg holdCheckMsg) tea.Cmd {
	h := m.holds[msg.pitch]
	if h == nil || h.gen != msg.gen {
		return nil // a newer press owns the note now
	}
	m.releaseHeld(h)
	if h.pending {
		// A second tap, not a hold: play it as a new note.
		m.hist.push(m.proj.Clone())
		return m.startHeld(h.ti, h.pitch, h.last)
	}
	return nil
}

func (m *Model) releaseHeld(h *keyHold) {
	delete(m.holds, h.pitch)
	tr, pitch := h.tr, h.pitch
	m.send(func(*engine.Engine) { tr.Inst.NoteOff(pitch) })
}

// releaseAllHeld silences every typed note (typing switched off, track
// changed, ...).
func (m *Model) releaseAllHeld() {
	for _, h := range m.holds {
		m.releaseHeld(h)
	}
}
