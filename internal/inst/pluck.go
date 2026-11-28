package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// PluckParams is the parameter set for the pluck synth.
type PluckParams struct {
	Osc1, Osc2 dsp.Wave
	Detune     float64 // osc2 offset in cents
	Mix        float64 // 0 = osc1 only, 1 = osc2 only
	Cutoff     float64 // Hz
	Res        float64 // 0..1
	EnvAmt     float64 // filter env depth in octaves
	FAttack    float64
	FDecay     float64
	FSustain   float64
	FRelease   float64
	Attack     float64
	Decay      float64
	Sustain    float64
	Release    float64
	Gain       float64 // linear
}

// DefaultPluck is a bright, plucky saw.
func DefaultPluck() PluckParams {
	return PluckParams{
		Osc1: dsp.Saw, Osc2: dsp.Square, Detune: 7, Mix: 0.35,
		Cutoff: 600, Res: 0.25, EnvAmt: 3.5,
		FAttack: 0.001, FDecay: 0.25, FSustain: 0.2, FRelease: 0.2,
		Attack: 0.002, Decay: 0.4, Sustain: 0.5, Release: 0.15,
		Gain: 0.5,
	}
}

type pluckVoice struct {
	o1, o2 dsp.Osc
	amp    dsp.ADSR
	fenv   dsp.ADSR
	filt   dsp.SVF
	pitch  int
	vel    float64
	freq   float64
	gated  bool
	age    uint64
}

// Pluck is a two-oscillator subtractive synth.
type Pluck struct {
	P      PluckParams
	sr     float64
	voices [MaxVoices]pluckVoice
	clock  uint64
}

// NewPluck returns a pluck synth at sample rate sr.
func NewPluck(sr float64, p PluckParams) *Pluck {
	return &Pluck{P: p, sr: sr}
}

func (s *Pluck) alloc() *pluckVoice {
	var oldest *pluckVoice
	for i := range s.voices {
		v := &s.voices[i]
		if !v.amp.Active() {
			return v
		}
		if oldest == nil || v.age < oldest.age {
			oldest = v
		}
	}
	return oldest
}

func (s *Pluck) NoteOn(pitch, vel int) {
	v := s.alloc()
	s.clock++
	p := &s.P
	v.pitch, v.vel, v.gated, v.age = pitch, float64(vel)/127, true, s.clock
	v.freq = dsp.MidiToFreq(float64(pitch))
	v.o1.Wave, v.o2.Wave = p.Osc1, p.Osc2
	if !v.amp.Active() {
		v.o1.Reset(0)
		v.o2.Reset(0)
		v.filt.Reset()
	}
	v.amp.Attack, v.amp.Decay, v.amp.Sustain, v.amp.Release = p.Attack, p.Decay, p.Sustain, p.Release
	v.fenv.Attack, v.fenv.Decay, v.fenv.Sustain, v.fenv.Release = p.FAttack, p.FDecay, p.FSustain, p.FRelease
	v.amp.Gate(s.sr)
	v.fenv.Gate(s.sr)
}

func (s *Pluck) NoteOff(pitch int) {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated && v.pitch == pitch {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.fenv.Ungate(s.sr)
		}
	}
}

func (s *Pluck) AllOff() {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.fenv.Ungate(s.sr)
		}
	}
}

func (s *Pluck) Render(l, r []float32) {
	p := &s.P
	ratio := math.Pow(2, p.Detune/1200)
	for i := range s.voices {
		v := &s.voices[i]
		if !v.amp.Active() {
			continue
		}
		f2 := v.freq * ratio
		g := p.Gain * v.vel
		for n := range l {
			x := (1-p.Mix)*v.o1.Next(v.freq, s.sr) + p.Mix*v.o2.Next(f2, s.sr)
			cut := p.Cutoff * math.Exp2(p.EnvAmt*v.fenv.Next(s.sr))
			x = v.filt.Process(x, cut, p.Res, s.sr)
			out := float32(x * v.amp.Next(s.sr) * g)
			l[n] += out
			r[n] += out
			if !v.amp.Active() {
				break
			}
		}
	}
}
