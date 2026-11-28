package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// PadParams extends the pluck core with unison and chorus.
type PadParams struct {
	PluckParams
	Spread float64 // unison detune spread, cents
	Chorus float64 // chorus mix 0..1
}

// DefaultPad is a slow, wide saw pad.
func DefaultPad() PadParams {
	p := DefaultPluck()
	p.Osc1, p.Osc2, p.Mix, p.Detune = dsp.Saw, dsp.Saw, 0.5, 12
	p.Cutoff, p.Res, p.EnvAmt = 1400, 0.15, 1
	p.FAttack, p.FDecay, p.FSustain, p.FRelease = 0.6, 1.5, 0.5, 1.2
	p.Attack, p.Decay, p.Sustain, p.Release = 0.5, 1.0, 0.8, 1.4
	p.Gain = 0.18
	return PadParams{PluckParams: p, Spread: 14, Chorus: 0.4}
}

const unison = 4

type padVoice struct {
	o1, o2 [unison]dsp.Osc
	amp    dsp.ADSR
	fenv   dsp.ADSR
	filt   dsp.SVF
	pitch  int
	vel    float64
	freq   float64
	gated  bool
	age    uint64
}

// Pad is a unison subtractive synth with stereo chorus.
type Pad struct {
	P      PadParams
	sr     float64
	voices [MaxVoices]padVoice
	clock  uint64
	mono   []float32 // scratch for the dry voice sum
	ch     chorus
}

// NewPad returns a pad synth at sample rate sr.
func NewPad(sr float64, p PadParams) *Pad {
	return &Pad{P: p, sr: sr, mono: make([]float32, 1024), ch: newChorus(sr)}
}

func (s *Pad) NoteOn(pitch, vel int) {
	var v *padVoice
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
	fresh := !v.amp.Active()
	v.pitch, v.vel, v.gated, v.age = pitch, float64(vel)/127, true, s.clock
	v.freq = dsp.MidiToFreq(float64(pitch))
	for u := 0; u < unison; u++ {
		v.o1[u].Wave, v.o2[u].Wave = p.Osc1, p.Osc2
		if fresh {
			// Spread start phases so unison doesn't start phase-locked.
			v.o1[u].Reset(float64(u) * 0.23)
			v.o2[u].Reset(float64(u) * 0.41)
		}
	}
	if fresh {
		v.filt.Reset()
	}
	v.amp.Attack, v.amp.Decay, v.amp.Sustain, v.amp.Release = p.Attack, p.Decay, p.Sustain, p.Release
	v.fenv.Attack, v.fenv.Decay, v.fenv.Sustain, v.fenv.Release = p.FAttack, p.FDecay, p.FSustain, p.FRelease
	v.amp.Gate(s.sr)
	v.fenv.Gate(s.sr)
}

func (s *Pad) NoteOff(pitch int) {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated && v.pitch == pitch {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.fenv.Ungate(s.sr)
		}
	}
}

func (s *Pad) AllOff() {
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated {
			v.gated = false
			v.amp.Ungate(s.sr)
			v.fenv.Ungate(s.sr)
		}
	}
}

func (s *Pad) Render(l, r []float32) {
	for len(l) > 0 {
		n := min(len(l), len(s.mono))
		s.render(l[:n], r[:n])
		l, r = l[n:], r[n:]
	}
}

func (s *Pad) render(l, r []float32) {
	p := &s.P
	mono := s.mono[:len(l)]
	clear(mono)
	var det [unison]float64
	for u := range det {
		// Symmetric spread: -1.5, -0.5, 0.5, 1.5 times spread/3
		det[u] = math.Pow(2, (float64(u)-1.5)*p.Spread/3/1200)
	}
	ratio := math.Pow(2, p.Detune/1200)
	for i := range s.voices {
		v := &s.voices[i]
		if !v.amp.Active() {
			continue
		}
		g := p.Gain * v.vel / unison * 2
		for n := range mono {
			var x float64
			for u := 0; u < unison; u++ {
				f := v.freq * det[u]
				x += (1-p.Mix)*v.o1[u].Next(f, s.sr) + p.Mix*v.o2[u].Next(f*ratio, s.sr)
			}
			cut := p.Cutoff * math.Exp2(p.EnvAmt*v.fenv.Next(s.sr))
			x = v.filt.Process(x, cut, p.Res, s.sr)
			mono[n] += float32(x * v.amp.Next(s.sr) * g)
			if !v.amp.Active() {
				break
			}
		}
	}
	s.ch.process(mono, l, r, p.Chorus)
}

// chorus is a two-tap modulated delay, one tap per side in opposite phase.
type chorus struct {
	sr    float64
	buf   []float32
	w     int
	phase float64
}

func newChorus(sr float64) chorus {
	return chorus{sr: sr, buf: make([]float32, int(0.05*sr))}
}

func (c *chorus) tap(delay float64) float64 {
	pos := float64(c.w) - delay
	n := len(c.buf)
	for pos < 0 {
		pos += float64(n)
	}
	i := int(pos)
	fr := pos - float64(i)
	a, b := c.buf[i%n], c.buf[(i+1)%n]
	return float64(a) + fr*float64(b-a)
}

// process adds mono plus chorused copies into l and r.
func (c *chorus) process(mono, l, r []float32, mix float64) {
	const rate, base, depth = 0.35, 0.008, 0.003
	for n, x := range mono {
		c.buf[c.w] = x
		lfo := math.Sin(2 * math.Pi * c.phase)
		dl := (base + depth*lfo) * c.sr
		dr := (base - depth*lfo) * c.sr
		wl, wr := c.tap(dl), c.tap(dr)
		dry := float64(x) * (1 - mix*0.5)
		l[n] += float32(dry + mix*wl)
		r[n] += float32(dry + mix*wr)
		c.w++
		if c.w == len(c.buf) {
			c.w = 0
		}
		c.phase += rate / c.sr
		if c.phase >= 1 {
			c.phase--
		}
	}
}
