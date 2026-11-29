// Package engine renders a song to audio in fixed blocks. The same code path
// serves live playback and offline export.
package engine

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

// MaxBlock is the largest block Process handles in one pass; bigger requests
// are split.
const MaxBlock = 1024

// Track is one mixer channel with its instrument and compiled events.
// Build it on the UI side; after it is handed to the engine, only touch it
// through Commands (except the atomic meter).
type Track struct {
	Inst   inst.Instrument
	Events []seq.Event
	Gain   float64 // linear
	Pan    float64 // -1..1
	Mute   bool
	Solo   bool
	// Inserts run on the track before volume and pan.
	Inserts []fx.Effect
	// Audio clips play alongside the instrument (audio tracks).
	Audio []AudioClip
	// Automation: volume in dB on top of Gain, and pan replacing Pan.
	VolAuto, PanAuto []AutoPoint

	idx    int
	skipOn int64   // note-ons before this frame are ignored (see MergeEvents)
	gl, gr float32 // gains used at the end of the last block, for ramps
	ramped bool
	bl, br [MaxBlock]float32
	peak   atomic.Uint32 // float32 bits, max since last read
}

// NewTrack returns a track at unity gain, centre pan.
func NewTrack(in inst.Instrument, ev []seq.Event) *Track {
	return &Track{Inst: in, Events: ev, Gain: 1}
}

// TakePeak returns the peak level since the last call and resets it.
func (t *Track) TakePeak() float32 {
	return math.Float32frombits(t.peak.Swap(0))
}

func (t *Track) notePeak(p float32) {
	for {
		old := t.peak.Load()
		if p <= math.Float32frombits(old) || t.peak.CompareAndSwap(old, math.Float32bits(p)) {
			return
		}
	}
}

// Song is everything the engine needs to play.
type Song struct {
	Timing seq.Timing
	Tracks []*Track
	Master float64 // linear
	// MasterInserts run on the summed mix before master volume.
	MasterInserts []fx.Effect
	Loop          bool
	LoopStart     int64 // ticks
	LoopEnd       int64 // ticks
	Beats         int   // beats per bar, for the metronome accent (0 = 4)
}

// Engine is the block renderer. Process is called from exactly one goroutine
// (the audio callback or the offline renderer); everything else talks to it
// through Send.
type Engine struct {
	sr      float64
	song    *Song
	playing bool
	pos     int64 // frames from song start
	q       queue

	posAtomic  atomic.Int64
	playAtomic atomic.Bool
	masterPeak atomic.Uint32
	load       atomic.Uint32 // float32 bits: peak share of real time spent in Process

	// Metronome and count-in. Clicks are added after the master bus.
	metro       bool
	ck          click
	ckBuf       [MaxBlock]float32
	counting    int64 // count-in frames left
	countPos    int64 // count-in frames elapsed
	countAtomic atomic.Int64
}

// New returns an engine at sample rate sr playing song (may be nil).
func New(sr float64, song *Song) *Engine {
	e := &Engine{sr: sr}
	e.setSong(song)
	return e
}

// SampleRate reports the engine rate.
func (e *Engine) SampleRate() float64 { return e.sr }

// Send queues a command for the audio thread. Returns false if the queue is
// full (the caller may retry next frame) or c is nil.
func (e *Engine) Send(c Command) bool {
	if c == nil {
		return false
	}
	return e.q.push(c)
}

// Position reports the playhead in frames (safe from any goroutine).
func (e *Engine) Position() int64 { return e.posAtomic.Load() }

// Playing reports transport state (safe from any goroutine).
func (e *Engine) Playing() bool { return e.playAtomic.Load() }

// TakeMasterPeak returns the master peak since last call.
func (e *Engine) TakeMasterPeak() float32 {
	return math.Float32frombits(e.masterPeak.Swap(0))
}

// --- methods below run on the audio thread (directly or inside Commands) ---

// Song returns the current song. Audio thread only.
func (e *Engine) Song() *Song { return e.song }

// SetSong swaps the song and re-seeks. Audio thread only.
func (e *Engine) SetSong(s *Song) { e.setSong(s) }

func (e *Engine) setSong(s *Song) {
	if e.song != nil {
		for _, t := range e.song.Tracks {
			t.Inst.AllOff()
		}
	}
	e.song = s
	e.seek(e.pos)
}

// Play starts the transport. Audio thread only.
func (e *Engine) Play() { e.playing = true; e.playAtomic.Store(true) }

// Stop halts the transport and releases notes. Audio thread only.
func (e *Engine) Stop() {
	e.playing = false
	e.playAtomic.Store(false)
	e.counting = 0
	e.countAtomic.Store(0)
	if e.song != nil {
		for _, t := range e.song.Tracks {
			t.Inst.AllOff()
		}
	}
}

// Locate moves the playhead to frame. Audio thread only.
func (e *Engine) Locate(frame int64) {
	if e.song != nil {
		for _, t := range e.song.Tracks {
			t.Inst.AllOff()
		}
	}
	e.seek(frame)
}

func (e *Engine) seek(frame int64) {
	if frame < 0 {
		frame = 0
	}
	e.pos = frame
	e.posAtomic.Store(frame)
	if e.song == nil {
		return
	}
	// First event whose frame is >= pos.
	tick := e.song.Timing.FrameToTick(frame)
	for _, t := range e.song.Tracks {
		i := seq.SearchTick(t.Events, tick)
		for i < len(t.Events) && e.song.Timing.TickToFrame(t.Events[i].Tick) < frame {
			i++
		}
		t.idx = i
		t.skipOn = 0
	}
}

// SetTiming changes tempo, keeping the playhead at the same musical
// position. Audio thread only.
func (e *Engine) SetTiming(t seq.Timing) {
	if e.song == nil {
		return
	}
	tick := e.song.Timing.FrameToTick(e.pos)
	e.song.Timing = t
	e.seek(t.TickToFrame(tick))
	for _, tr := range e.song.Tracks {
		for _, fxi := range tr.Inserts {
			fxi.SetTempo(t.BPM)
		}
		if ti, ok := tr.Inst.(interface{ SetTempo(float64) }); ok {
			ti.SetTempo(t.BPM)
		}
	}
	for _, fxi := range e.song.MasterInserts {
		fxi.SetTempo(t.BPM)
	}
}

// SetEvents replaces a track's events after an edit, releasing that track's
// held notes (so deleted notes cannot hang) and re-indexing it at the current
// playhead. Audio thread only.
func (e *Engine) SetEvents(t *Track, ev []seq.Event) {
	t.Inst.AllOff()
	t.Events = ev
	if e.song == nil {
		return
	}
	i := seq.SearchTick(ev, e.song.Timing.FrameToTick(e.pos))
	for i < len(ev) && e.song.Timing.TickToFrame(ev[i].Tick) < e.pos {
		i++
	}
	t.idx = i
}

// MergeEvents swaps in events while recording: unlike SetEvents it does not
// release held notes, and it ignores note-ons in the next skip ticks so a
// note recorded just ahead of the playhead (by quantize) doesn't sound a
// second time. Note-offs still fire, so nothing can hang. Audio thread only.
func (e *Engine) MergeEvents(t *Track, ev []seq.Event, skip int64) {
	t.Events = ev
	if e.song == nil {
		return
	}
	tm := e.song.Timing
	i := seq.SearchTick(ev, tm.FrameToTick(e.pos))
	for i < len(ev) && tm.TickToFrame(ev[i].Tick) < e.pos {
		i++
	}
	t.idx = i
	t.skipOn = tm.TickToFrame(tm.FrameToTick(e.pos) + skip)
}

// Process renders len(l) frames into l and r (overwriting them).
func (e *Engine) Process(l, r []float32) {
	t0 := time.Now()
	frames := len(l)
	for {
		c, ok := e.q.pop()
		if !ok {
			break
		}
		c(e)
	}
	for len(l) > 0 {
		n := len(l)
		if n > MaxBlock {
			n = MaxBlock
		}
		e.block(l[:n], r[:n])
		l, r = l[n:], r[n:]
	}
	e.posAtomic.Store(e.pos)
	e.noteLoad(t0, frames)
}

func (e *Engine) block(l, r []float32) {
	for i := range l {
		l[i], r[i] = 0, 0
	}
	s := e.song
	if s == nil {
		return
	}
	n := len(l)
	tick := s.Timing.FrameToTick(e.pos) // for automation; before pos moves
	for _, t := range s.Tracks {
		clear(t.bl[:n])
		clear(t.br[:n])
	}
	clear(e.ckBuf[:n])
	start := 0
	if e.counting > 0 {
		// Count-in: clicks only; instruments keep rendering their tails.
		cnt := int(min(int64(n), e.counting))
		e.countClicks(0, cnt)
		e.renderTracks(0, cnt, false)
		e.counting -= int64(cnt)
		e.countAtomic.Store(e.counting)
		start = cnt
		if e.counting == 0 {
			e.Play()
		}
	}
	if start == n {
		// whole block was count-in
	} else if !e.playing {
		e.renderTracks(start, n-start, false)
		e.renderClick(e.ckBuf[start:n])
	} else {
		looping := s.Loop && s.LoopEnd > s.LoopStart
		var ls, le int64
		if looping {
			ls, le = s.Timing.TickToFrame(s.LoopStart), s.Timing.TickToFrame(s.LoopEnd)
			if e.pos >= le {
				e.Locate(ls)
			}
		}
		off := start
		for off < n {
			cnt := n - off
			if looping {
				if rem := le - e.pos; int64(cnt) > rem {
					cnt = int(rem)
				}
			}
			e.renderTracks(off, cnt, true)
			if e.metro {
				e.songClicks(off, cnt)
			} else {
				e.renderClick(e.ckBuf[off : off+cnt])
			}
			e.pos += int64(cnt)
			off += cnt
			if looping && e.pos >= le {
				e.Locate(ls)
			}
		}
	}
	e.mix(l, r, tick)
}

// renderTracks renders frames [off, off+cnt) of the block, firing events that
// fall inside them when seq is true. e.pos corresponds to frame off.
func (e *Engine) renderTracks(off, cnt int, seqOn bool) {
	s := e.song
	end := e.pos + int64(cnt)
	for _, t := range s.Tracks {
		cur := off
		if seqOn {
			for t.idx < len(t.Events) {
				ev := t.Events[t.idx]
				f := s.Timing.TickToFrame(ev.Tick)
				if f >= end {
					break
				}
				at := off + int(f-e.pos)
				if at > cur {
					t.Inst.Render(t.bl[cur:at], t.br[cur:at])
					cur = at
				}
				if ev.Kind == seq.NoteOn {
					if f >= t.skipOn {
						t.Inst.NoteOn(int(ev.Pitch), int(ev.Vel))
					}
				} else {
					t.Inst.NoteOff(int(ev.Pitch))
				}
				t.idx++
			}
		}
		if cur < off+cnt {
			t.Inst.Render(t.bl[cur:off+cnt], t.br[cur:off+cnt])
		}
		if seqOn {
			e.renderAudio(t, off, cnt)
		}
	}
}

func (e *Engine) mix(l, r []float32, tick int64) {
	s := e.song
	solo := false
	for _, t := range s.Tracks {
		if t.Solo {
			solo = true
			break
		}
	}
	n := len(l)
	for _, t := range s.Tracks {
		// Inserts always run so tails and state stay continuous through mutes.
		for _, fxi := range t.Inserts {
			fxi.Process(t.bl[:n], t.br[:n])
		}
	}
	for _, t := range s.Tracks {
		var pk float32
		if t.Mute || (solo && !t.Solo) {
			t.notePeak(0)
			continue
		}
		// Ramp from the last block's gains to this block's, so fader moves
		// and automation never click.
		gl, gr := t.trackGains(tick)
		if !t.ramped {
			t.gl, t.gr, t.ramped = gl, gr, true
		}
		dl, dr := (gl-t.gl)/float32(n), (gr-t.gr)/float32(n)
		cl, cr := t.gl, t.gr
		t.gl, t.gr = gl, gr
		for i := 0; i < n; i++ {
			cl += dl
			cr += dr
			a, b := t.bl[i]*cl, t.br[i]*cr
			l[i] += a
			r[i] += b
			pk = max(pk, abs32(a), abs32(b))
		}
		t.notePeak(pk)
	}
	for _, fxi := range s.MasterInserts {
		fxi.Process(l, r)
	}
	m := float32(s.Master)
	var pk float32
	for i := 0; i < n; i++ {
		l[i] = l[i]*m + e.ckBuf[i]
		r[i] = r[i]*m + e.ckBuf[i]
		pk = max(pk, abs32(l[i]), abs32(r[i]))
	}
	for {
		old := e.masterPeak.Load()
		if pk <= math.Float32frombits(old) || e.masterPeak.CompareAndSwap(old, math.Float32bits(pk)) {
			break
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
