package engine

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// AutoPoint is one automation breakpoint: a value at a song tick. Values
// are linear between points and held before the first and after the last.
type AutoPoint struct {
	Tick int64
	V    float64
}

// AutoValue returns the curve's value at tick, and false for an empty curve.
func AutoValue(pts []AutoPoint, tick int64) (float64, bool) {
	if len(pts) == 0 {
		return 0, false
	}
	if tick <= pts[0].Tick {
		return pts[0].V, true
	}
	// Binary search for the last point at or before tick.
	lo, hi := 0, len(pts)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if pts[mid].Tick <= tick {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == len(pts)-1 {
		return pts[lo].V, true
	}
	a, b := pts[lo], pts[lo+1]
	f := float64(tick-a.Tick) / float64(b.Tick-a.Tick)
	return a.V + (b.V-a.V)*f, true
}

// SetAutomation replaces a track's volume (dB offset on top of the fader)
// and pan curves. Points must be sorted by tick. Engine thread only.
func (e *Engine) SetAutomation(t *Track, vol, pan []AutoPoint) {
	t.VolAuto, t.PanAuto = vol, pan
}

// trackGains is the track's left/right gain at tick, automation included.
func (t *Track) trackGains(tick int64) (float32, float32) {
	gain, pan := t.Gain, t.Pan
	if db, ok := AutoValue(t.VolAuto, tick); ok {
		gain *= dsp.DbToGain(db)
	}
	if p, ok := AutoValue(t.PanAuto, tick); ok {
		pan = math.Max(-1, math.Min(1, p))
	}
	pl, pr := dsp.PanGains(pan)
	return float32(gain * pl * math.Sqrt2), float32(gain * pr * math.Sqrt2) // unity at centre
}
