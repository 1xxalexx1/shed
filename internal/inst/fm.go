package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// FMParams configures the 2-operator FM synth.
type FMParams struct {
	Ratio      float64 // modulator:carrier frequency ratio
	Index      float64 // peak modulation index
	IndexDecay float64 // seconds for the index envelope to fall to sustain
	IndexSus   float64 // index sustain level 0..1
	Feedback   float64 // modulator self-feedback 0..1
	Attack     float64
	Decay      float64
	Sustain    float64
	Release    float64
	Gain       float64
}

// DefaultFM is an electric-piano-ish tone.
func DefaultFM() FMParams {
	return FMParams{Ratio: 1, Index: 3, IndexDecay: 0.6, IndexSus: 0.15, Feedback: 0.1,
		Attack: 0.002, Decay: 1.2, Sustain: 0.3, Release: 0.4, Gain: 0.35}
}

type fmVoice struct {
	pc, pm float64 // carrier and modulator phase
	prev   float64 // last modulator output for feedback
	amp    dsp.ADSR
	ienv   dsp.ADSR
	pitch  int
	vel    float64
	freq   float64
	gated  bool
	age    uint64
}

// FM is a two-operator phase-modulation synth.
type FM struct {
	P      FMParams
	sr     float64
	voices [MaxVoices]fmVoice
	clock  uint64
}

// NewFM returns an FM synth at sample rate sr.
func NewFM(sr float64, p FMParams) *FM { return &FM{P: p, sr: sr} }

func (s *FM) NoteOn(pitch, vel int) {
	var v *fmVoice
	for i := range s.voices {
		c := &s.voices[i]
		if !c.amp.Active() {
			v = c
			break
		}
		if v == nil || c.age < v.age {
			v = c
		}
	}
	s.clock++
	p := &s.P
	if !v.amp.Active() {
		v.pc, v.pm, v.prev = 0, 0, 0
	}
	v.pitch, v.vel, v.gated, v.age = pitch, float64(vel)/127, true, s.clock
	v.freq = dsp.MidiToFreq(float64(pitch))
	v.amp.Attack, v.amp.Decay, v.amp.Sustain, v.amp.Release = p.Attack, p.Decay, p.Sustain, p.Release
	v.ienv.Attack, v.ienv.Decay, v.ienv.Sustain, v.ienv.Release = 0, p.IndexDecay, p.IndexSus, p.Release
	v.amp.Gate(s.sr)
	v.ienv.Gate(s.sr)
}

func (s *FM) NoteOff(pitch int) {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated && v.pitch == pitch {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.ienv.Ungate(s.sr)
		}
	}
}

func (s *FM) AllOff() {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.ienv.Ungate(s.sr)
		}
	}
}

func (s *FM) Render(l, r []float32) {
	p := &s.P
	for i := range s.voices {
		v := &s.voices[i]
		if !v.amp.Active() {
			continue
		}
		dc := v.freq / s.sr
		dm := dc * p.Ratio
		// Velocity also brightens: harder notes modulate more.
		idx := p.Index * (0.5 + 0.5*v.vel)
		g := p.Gain * v.vel
		for n := range l {
			mod := math.Sin(2*math.Pi*v.pm + p.Feedback*math.Pi*v.prev)
			v.prev = mod
			x := math.Sin(2*math.Pi*v.pc + idx*v.ienv.Next(s.sr)*mod)
			out := float32(x * v.amp.Next(s.sr) * g)
			l[n] += out
			r[n] += out
			v.pc += dc
			v.pm += dm
			if v.pc >= 1 {
				v.pc -= math.Floor(v.pc)
			}
			if v.pm >= 1 {
				v.pm -= math.Floor(v.pm)
			}
			if !v.amp.Active() {
				break
			}
		}
	}
}
