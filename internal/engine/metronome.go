package engine

import (
	"math"

	"github.com/1xxalexx1/shed/internal/seq"
)

// click is the metronome voice: a short decaying sine blip.
type click struct {
	ph, inc, env, dec float64
	amp               float32
}

func (e *Engine) trigger(accent bool) {
	f, a := 1250.0, float32(0.3)
	if accent {
		f, a = 2100, 0.45
	}
	// Start at a quarter cycle: a sharp attack exactly on the beat.
	e.ck = click{ph: 0.25, inc: f / e.sr, env: 1, dec: math.Exp(math.Log(0.001) / (0.03 * e.sr)), amp: a}
}

// renderClick adds the click voice into buf.
func (e *Engine) renderClick(buf []float32) {
	c := &e.ck
	if c.env < 1e-4 {
		return
	}
	for i := range buf {
		buf[i] += float32(math.Sin(2*math.Pi*c.ph)*c.env) * c.amp
		c.ph += c.inc
		if c.ph >= 1 {
			c.ph--
		}
		c.env *= c.dec
		if c.env < 1e-4 {
			return
		}
	}
}

func (s *Song) beatsPerBar() int64 {
	if s.Beats > 0 {
		return int64(s.Beats)
	}
	return 4
}

// songClicks renders metronome clicks for song frames [e.pos, e.pos+cnt)
// into ck[off:off+cnt], one per beat with the bar's first beat accented.
func (e *Engine) songClicks(off, cnt int) {
	s := e.song
	end := e.pos + int64(cnt)
	b := s.Timing.FrameToTick(e.pos) / seq.PPQ
	if s.Timing.TickToFrame(b*seq.PPQ) < e.pos {
		b++
	}
	cur := off
	for {
		f := s.Timing.TickToFrame(b * seq.PPQ)
		if f >= end {
			break
		}
		at := off + int(f-e.pos)
		e.renderClick(e.ckBuf[cur:at])
		cur = at
		e.trigger(b%s.beatsPerBar() == 0)
		b++
	}
	e.renderClick(e.ckBuf[cur : off+cnt])
}

// countClicks renders count-in clicks for count-in frames [e.countPos,
// e.countPos+cnt) into ck[off:off+cnt].
func (e *Engine) countClicks(off, cnt int) {
	fpb := e.song.Timing.FramesPerTick() * seq.PPQ
	end := e.countPos + int64(cnt)
	k := int64(math.Ceil(float64(e.countPos) / fpb))
	cur := off
	for {
		f := int64(math.Ceil(float64(k) * fpb))
		if f >= end {
			break
		}
		at := off + int(f-e.countPos)
		e.renderClick(e.ckBuf[cur:at])
		cur = at
		e.trigger(k%e.song.beatsPerBar() == 0)
		k++
	}
	e.renderClick(e.ckBuf[cur : off+cnt])
	e.countPos = end
}

// SetMetronome turns the click on or off during playback. Audio thread.
func (e *Engine) SetMetronome(on bool) { e.metro = on }

// PlayCountIn counts in for bars bars of clicks, then starts the transport
// on the exact frame. bars <= 0 plays at once. Audio thread.
func (e *Engine) PlayCountIn(bars int) {
	if e.song == nil || bars <= 0 {
		e.Play()
		return
	}
	beats := float64(int64(bars) * e.song.beatsPerBar())
	e.counting = int64(math.Ceil(beats * e.song.Timing.FramesPerTick() * seq.PPQ))
	e.countPos = 0
	e.countAtomic.Store(e.counting)
}

// CountIn reports the frames left in a count-in, 0 when not counting
// (safe from any goroutine).
func (e *Engine) CountIn() int64 { return e.countAtomic.Load() }
