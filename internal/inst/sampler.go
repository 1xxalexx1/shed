package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// Sample is decoded audio shared by every voice (and every track) using it.
// It is never modified after loading.
type Sample struct {
	L, R []float32
	Rate float64
}

// SamplerParams configures playback.
type SamplerParams struct {
	Root      int     // MIDI note that plays the sample at its own pitch
	Chromatic bool    // false: one-shot, every note plays at the original pitch
	Start     float64 // start point, 0..1 of the sample
	Loop      bool
	LoopStart float64 // 0..1
	LoopEnd   float64 // 0..1, > LoopStart
	Attack    float64
	Decay     float64
	Sustain   float64
	Release   float64
	Gain      float64
}

// DefaultSampler plays the whole sample chromatically from C4.
func DefaultSampler() SamplerParams {
	return SamplerParams{Root: 60, Chromatic: true, LoopEnd: 1,
		Attack: 0.001, Decay: 0.1, Sustain: 1, Release: 0.1, Gain: 0.8}
}

type samplerVoice struct {
	pos   float64
	inc   float64
	amp   dsp.ADSR
	pitch int
	vel   float64
	gated bool
	age   uint64
}

// Sampler plays a Sample.
type Sampler struct {
	P      SamplerParams
	S      *Sample // may be nil: silent
	sr     float64
	voices [MaxVoices]samplerVoice
	clock  uint64
}

// NewSampler returns a sampler at sample rate sr playing s (nil = silent).
func NewSampler(sr float64, p SamplerParams, s *Sample) *Sampler {
	return &Sampler{P: p, S: s, sr: sr}
}

func (s *Sampler) NoteOn(pitch, vel int) {
	if s.S == nil || len(s.S.L) == 0 {
		return
	}
	var v *samplerVoice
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
	semis := 0.0
	if p.Chromatic {
		semis = float64(pitch - p.Root)
	}
	n := float64(len(s.S.L))
	v.pos = math.Min(math.Max(p.Start, 0), 1) * (n - 1)
	v.inc = s.S.Rate / s.sr * math.Exp2(semis/12)
	v.pitch, v.vel, v.gated, v.age = pitch, float64(vel)/127, true, s.clock
	v.amp.Attack, v.amp.Decay, v.amp.Sustain, v.amp.Release = p.Attack, p.Decay, p.Sustain, p.Release
	v.amp.Gate(s.sr)
}

func (s *Sampler) NoteOff(pitch int) {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated && v.pitch == pitch {
			v.gated = false
			v.amp.Ungate(s.sr)
		}
	}
}

func (s *Sampler) AllOff() {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated {
			v.gated = false
			v.amp.Ungate(s.sr)
		}
	}
}

func (s *Sampler) Render(l, r []float32) {
	smp := s.S
	if smp == nil || len(smp.L) < 2 {
		return
	}
	p := &s.P
	n := len(smp.L)
	last := float64(n - 1)
	ls, le := p.LoopStart*last, p.LoopEnd*last
	looping := p.Loop && le-ls >= 2
	for i := range s.voices {
		v := &s.voices[i]
		if !v.amp.Active() {
			continue
		}
		g := float32(p.Gain * v.vel)
		for k := range l {
			if looping && v.pos >= le {
				v.pos = ls + math.Mod(v.pos-le, le-ls)
			}
			if v.pos >= last {
				v.amp.Kill()
				break
			}
			j := int(v.pos)
			fr := float32(v.pos - float64(j))
			a := smp.L[j] + fr*(smp.L[j+1]-smp.L[j])
			b := smp.R[j] + fr*(smp.R[j+1]-smp.R[j])
			e := float32(v.amp.Next(s.sr)) * g
			l[k] += a * e
			r[k] += b * e
			v.pos += v.inc
			if !v.amp.Active() {
				break
			}
		}
	}
}
