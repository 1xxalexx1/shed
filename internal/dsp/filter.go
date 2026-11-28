package dsp

import "math"

// FilterMode selects the state-variable filter output.
type FilterMode int

const (
	LowPass FilterMode = iota
	HighPass
	BandPass
)

// SVF is a topology-preserving-transform state variable filter (Simper).
// Stable under fast cutoff modulation.
type SVF struct {
	Mode FilterMode

	ic1, ic2 float64
	// cached coefficients
	lastCut, lastRes, lastSR float64
	a1, a2, a3, k            float64
}

// Reset clears the filter state.
func (f *SVF) Reset() { f.ic1, f.ic2 = 0, 0 }

func (f *SVF) update(cutoff, res, sr float64) {
	if cutoff == f.lastCut && res == f.lastRes && sr == f.lastSR {
		return
	}
	f.lastCut, f.lastRes, f.lastSR = cutoff, res, sr
	c := cutoff
	if c < 10 {
		c = 10
	}
	if max := sr * 0.49; c > max {
		c = max
	}
	if res < 0 {
		res = 0
	} else if res > 0.98 {
		res = 0.98
	}
	g := math.Tan(math.Pi * c / sr)
	f.k = 2 - 2*res
	f.a1 = 1 / (1 + g*(g+f.k))
	f.a2 = g * f.a1
	f.a3 = g * f.a2
}

// Process filters one sample. cutoff in Hz, res in [0, 1).
func (f *SVF) Process(x, cutoff, res, sr float64) float64 {
	f.update(cutoff, res, sr)
	v3 := x - f.ic2
	v1 := f.a1*f.ic1 + f.a2*v3
	v2 := f.ic2 + f.a2*f.ic1 + f.a3*v3
	f.ic1 = 2*v1 - f.ic1
	f.ic2 = 2*v2 - f.ic2
	switch f.Mode {
	case HighPass:
		return x - f.k*v1 - v2
	case BandPass:
		return v1
	}
	return v2
}
