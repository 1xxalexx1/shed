package dsp

import "math"

// Wave selects an oscillator waveform.
type Wave int

const (
	Sine Wave = iota
	Saw
	Square
	Triangle
)

// ParseWave maps a name ("sine", "saw", "square", "tri") to a Wave.
func ParseWave(s string) (Wave, bool) {
	switch s {
	case "sine":
		return Sine, true
	case "saw":
		return Saw, true
	case "square":
		return Square, true
	case "tri", "triangle":
		return Triangle, true
	}
	return Sine, false
}

func (w Wave) String() string {
	switch w {
	case Saw:
		return "saw"
	case Square:
		return "square"
	case Triangle:
		return "tri"
	}
	return "sine"
}

// Osc is a band-limited (PolyBLEP saw/square) oscillator. The zero value is a sine at
// phase 0.
type Osc struct {
	Wave  Wave
	phase float64 // [0, 1)
}

// Reset sets the phase back to p in [0, 1).
func (o *Osc) Reset(p float64) {
	o.phase = p - math.Floor(p)
}

// polyBLEP returns the band-limiting correction for a discontinuity at t=0.
func polyBLEP(t, dt float64) float64 {
	if t < dt {
		t /= dt
		return t + t - t*t - 1
	}
	if t > 1-dt {
		t = (t - 1) / dt
		return t*t + t + t + 1
	}
	return 0
}

// Next returns one sample in [-1, 1] at frequency freq (Hz) and sample rate sr.
func (o *Osc) Next(freq, sr float64) float64 {
	dt := freq / sr
	if dt < 0 {
		dt = -dt
	}
	if dt > 0.5 {
		dt = 0.5
	}
	t := o.phase
	var v float64
	switch o.Wave {
	case Sine:
		v = math.Sin(2 * math.Pi * t)
	case Saw:
		v = 2*t - 1
		v -= polyBLEP(t, dt)
	case Triangle:
		// Harmonics fall at 1/n^2, so the naive shape aliases very little.
		if t < 0.25 {
			v = 4 * t
		} else if t < 0.75 {
			v = 2 - 4*t
		} else {
			v = 4*t - 4
		}
	case Square:
		if t < 0.5 {
			v = 1
		} else {
			v = -1
		}
		v += polyBLEP(t, dt)
		t2 := t + 0.5
		if t2 >= 1 {
			t2 -= 1
		}
		v -= polyBLEP(t2, dt)
	}
	o.phase += dt
	if o.phase >= 1 {
		o.phase -= math.Floor(o.phase)
	}
	return v
}
