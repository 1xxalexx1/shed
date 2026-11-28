package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// Wave is a wavetable synth: two morphing wavetable oscillators with
// unison and warp, a sub and noise, a driven multimode filter, three
// envelopes, two LFOs and an 8-slot modulation matrix.

const (
	MaxUnison = 8
	ModSlots  = 8
	ctrlRate  = 32 // samples between modulation updates
)

// Warp modes bend the oscillator's read phase.
const (
	WarpOff = iota
	WarpSync
	WarpBend
	WarpMirror
	WarpFM // phase-modulated by the other oscillator
)

var WarpNames = []string{"off", "sync", "bend", "mirror", "fm"}

// Filter modes.
const (
	FiltOff = iota
	FiltLP12
	FiltLP24
	FiltHP12
	FiltBP
)

var FilterNames = []string{"off", "lp12", "lp24", "hp12", "bp"}

// LFO shapes.
const (
	LFOSine = iota
	LFOTri
	LFOSaw
	LFOSquare
	LFOSH // sample and hold
)

var LFOShapeNames = []string{"sine", "tri", "saw", "square", "s&h"}

// LFOSyncNames are tempo divisions; "off" means Rate is in Hz. Values are
// in beats per cycle.
var LFOSyncNames = []string{"off", "4/1", "2/1", "1/1", "1/2", "1/4", "1/8", "1/16", "1/4t", "1/8t", "1/8d"}
var lfoSyncBeats = []float64{0, 16, 8, 4, 2, 1, 0.5, 0.25, 2.0 / 3, 1.0 / 3, 0.75}

// Mod sources.
const (
	SrcNone = iota
	SrcEnv1
	SrcEnv2
	SrcEnv3
	SrcLFO1
	SrcLFO2
	SrcVel
	SrcNote
	SrcRandom
	numSrc
)

var ModSourceNames = []string{"none", "env1", "env2", "env3", "lfo1", "lfo2", "velocity", "note", "random"}

// Mod destinations.
const (
	DstNone = iota
	DstOsc1Pos
	DstOsc2Pos
	DstOsc1Pitch
	DstOsc2Pitch
	DstOsc1Level
	DstOsc2Level
	DstOsc1Warp
	DstOsc2Warp
	DstOsc1Detune
	DstOsc2Detune
	DstCutoff
	DstRes
	DstDrive
	DstSub
	DstNoise
	DstPan
	DstVolume
	numDst
)

var ModDestNames = []string{"none", "osc1 pos", "osc2 pos", "osc1 pitch", "osc2 pitch", "osc1 level", "osc2 level",
	"osc1 warp", "osc2 warp", "osc1 detune", "osc2 detune", "cutoff", "resonance", "drive", "sub", "noise", "pan", "volume"}

// WaveOsc is one wavetable oscillator.
type WaveOsc struct {
	On      bool
	Table   int     // index into Wavetables()
	Pos     float64 // morph position 0..1
	Oct     int
	Semi    int
	Fine    float64 // cents
	Level   float64 // 0..1
	Pan     float64 // -1..1
	Unison  int     // 1..MaxUnison
	Detune  float64 // total unison spread, cents
	Spread  float64 // unison stereo width 0..1
	Warp    int
	WarpAmt float64 // 0..1
}

// EnvParams is an ADSR.
type EnvParams struct{ Attack, Decay, Sustain, Release float64 }

// LFOParams configures one LFO.
type LFOParams struct {
	Shape  int
	Rate   float64 // Hz, used when Sync == 0
	Sync   int     // index into LFOSyncNames
	Retrig bool    // restart on each note (else free-running)
}

// ModSlot routes Src to Dst. Amount is -1..1 of the destination's range.
type ModSlot struct {
	Src, Dst int
	Amount   float64
}

// WaveParams is the full patch.
type WaveParams struct {
	Osc        [2]WaveOsc
	SubLevel   float64 // sine one octave below osc 1
	NoiseLevel float64
	Filter     int
	Cutoff     float64      // Hz
	Res        float64      // 0..1
	Drive      float64      // 0..1
	KeyTrack   float64      // 0..1: cutoff follows the note
	Env        [3]EnvParams // env1 is the amp envelope
	LFO        [2]LFOParams
	Mod        [ModSlots]ModSlot
	Mono       bool
	Glide      float64 // seconds
	Gain       float64
}

// DefaultWave is a warm two-oscillator saw-ish patch with an env-swept filter.
func DefaultWave() WaveParams {
	p := WaveParams{
		Osc: [2]WaveOsc{
			{On: true, Table: 0, Pos: 0.67, Level: 0.8, Unison: 3, Detune: 18, Spread: 0.6},
			{On: true, Table: 1, Pos: 0.2, Oct: -1, Level: 0.5, Unison: 1, Detune: 10, Spread: 0.5},
		},
		Filter: FiltLP24, Cutoff: 900, Res: 0.25, Drive: 0.1, KeyTrack: 0.5,
		Env: [3]EnvParams{
			{0.005, 0.3, 0.75, 0.3},
			{0.002, 0.45, 0.2, 0.3},
			{0.5, 1, 0.5, 0.5},
		},
		LFO:  [2]LFOParams{{Shape: LFOSine, Rate: 0.3}, {Shape: LFOTri, Rate: 5, Sync: 0}},
		Gain: 0.35,
	}
	p.Mod[0] = ModSlot{SrcEnv2, DstCutoff, 0.5}
	p.Mod[1] = ModSlot{SrcLFO1, DstOsc1Pos, 0.15}
	p.Mod[2] = ModSlot{SrcVel, DstCutoff, 0.2}
	return p
}

type waveOscState struct {
	ph [MaxUnison]float64
}

type waveVoice struct {
	osc      [2]waveOscState
	mono     [2][ctrlRate]float32 // each osc's last block, for fm warp
	env      [3]dsp.ADSR
	lfoPh    [2]float64
	lfoSH    [2]float64
	fl       [2]dsp.SVF // L: stage 1, stage 2
	fr       [2]dsp.SVF
	subPh    float64
	pitch    int     // target note
	cur      float64 // gliding pitch in semitones
	vel      float64
	rnd      float64
	gated    bool
	age      uint64
	noise    dsp.Noise
	ctrl     int // samples left until the next modulation update
	mods     [numDst]float64
	srcs     [numSrc]float64
	dphi     [2][MaxUnison]float64 // phase increments
	ugl, ugr [2][MaxUnison]float32 // unison pan gains
	mip      [2]int
	pos      [2]float64
	warp     [2]float64
	lvl      [2]float32
	cut, res float64
	drive    float64
	sub, nz  float32
	pl, pr   float32
	vol      float32
	subInc   float64
	rowA     [2][]float32 // table rows either side of the morph position
	rowB     [2][]float32
	frac     [2]float32 // morph between rowA and rowB
	bendC    [2]float64 // bend warp curve constant
	syncR    [2]float64 // sync warp ratio
}

// Wave is the wavetable synth instrument.
type Wave struct {
	P      WaveParams
	sr     float64
	bpm    float64
	tabs   []*Wavetable
	voices [MaxVoices]waveVoice
	clock  uint64
	free   [2]float64        // free-running LFO phases
	freeSH [2]float64        // free-running sample-and-hold values
	bl, br [ctrlRate]float32 // block scratch
	acc    [ctrlRate]float32
	held   [MaxVoices]int
	nheld  int
	last   float64 // last note played, for glide
	rng    dsp.Noise
}

// NewWave returns a wavetable synth at sample rate sr and tempo bpm.
func NewWave(sr, bpm float64, p WaveParams) *Wave {
	s := &Wave{P: p, sr: sr, bpm: bpm, tabs: Wavetables(), last: -1}
	for i := range s.voices {
		s.voices[i].noise = dsp.NewNoise(uint32(i*7919 + 1))
	}
	s.rng = dsp.NewNoise(12345)
	return s
}

// SetTempo sets the tempo used by synced LFOs. Audio thread.
func (s *Wave) SetTempo(bpm float64) { s.bpm = bpm }

func (s *Wave) lfoHz(i int) float64 {
	l := &s.P.LFO[i]
	if l.Sync > 0 && l.Sync < len(lfoSyncBeats) && s.bpm > 0 {
		return s.bpm / 60 / lfoSyncBeats[l.Sync]
	}
	return l.Rate
}

func (s *Wave) NoteOn(pitch, vel int) {
	p := &s.P
	if p.Mono {
		legato := s.nheld > 0
		if s.nheld < len(s.held) {
			s.held[s.nheld] = pitch
			s.nheld++
		}
		v := &s.voices[0]
		if legato && v.amp().Active() {
			v.pitch, v.gated = pitch, true
			return
		}
		s.start(v, pitch, vel)
		return
	}
	var v *waveVoice
	for i := range s.voices {
		c := &s.voices[i]
		if !c.amp().Active() {
			v = c
			break
		}
		if v == nil || c.age < v.age {
			v = c
		}
	}
	s.start(v, pitch, vel)
}

func (v *waveVoice) amp() *dsp.ADSR { return &v.env[0] }

func (s *Wave) start(v *waveVoice, pitch, vel int) {
	p := &s.P
	s.clock++
	fresh := !v.amp().Active()
	v.pitch, v.vel, v.gated, v.age = pitch, float64(vel)/127, true, s.clock
	v.cur = float64(pitch)
	if p.Glide > 0 && s.last >= 0 {
		v.cur = s.last
	}
	s.last = float64(pitch)
	v.rnd = s.rng.Next()
	if fresh {
		for o := range v.osc {
			for u := range v.osc[o].ph {
				// Spread unison phases so voices don't start in phase.
				v.osc[o].ph[u] = float64(u) * 0.618034
				v.osc[o].ph[u] -= math.Floor(v.osc[o].ph[u])
			}
		}
		v.mono = [2][ctrlRate]float32{}
		v.subPh = 0
		for i := range v.fl {
			v.fl[i].Reset()
			v.fr[i].Reset()
		}
	}
	for i := range v.lfoPh {
		if p.LFO[i].Retrig || fresh {
			v.lfoPh[i] = 0
			v.lfoSH[i] = s.rng.Next()
		}
	}
	for i := range v.env {
		e := &p.Env[i]
		v.env[i].Attack, v.env[i].Decay, v.env[i].Sustain, v.env[i].Release = e.Attack, e.Decay, e.Sustain, e.Release
		v.env[i].Gate(s.sr)
	}
	v.ctrl = 0
}

func (s *Wave) release(v *waveVoice) {
	v.gated = false
	for i := range v.env {
		v.env[i].Ungate(s.sr)
	}
}

func (s *Wave) NoteOff(pitch int) {
	if s.P.Mono {
		k := 0
		for i := 0; i < s.nheld; i++ {
			if s.held[i] != pitch {
				s.held[k] = s.held[i]
				k++
			}
		}
		s.nheld = k
		v := &s.voices[0]
		if !v.gated || v.pitch != pitch {
			return
		}
		if k > 0 {
			v.pitch = s.held[k-1] // fall back to the last key still held
			s.last = float64(v.pitch)
			return
		}
		s.release(v)
		return
	}
	for i := range s.voices {
		v := &s.voices[i]
		if v.gated && v.pitch == pitch {
			s.release(v)
		}
	}
}

func (s *Wave) AllOff() {
	s.nheld = 0
	for i := range s.voices {
		if s.voices[i].gated {
			s.release(&s.voices[i])
		}
	}
}

func clamp01(x float64) float64 { return math.Min(1, math.Max(0, x)) }

func lfoShape(shape int, ph, sh float64) float64 {
	switch shape {
	case LFOTri:
		return 1 - 4*math.Abs(ph-0.5)
	case LFOSaw:
		return 2*ph - 1
	case LFOSquare:
		if ph < 0.5 {
			return 1
		}
		return -1
	case LFOSH:
		return sh
	}
	return math.Sin(2 * math.Pi * ph)
}

// update recomputes the voice's modulated parameters; n is the number of
// samples until the next update.
func (s *Wave) update(v *waveVoice, n int) {
	p := &s.P
	dt := float64(n) / s.sr
	// Sources.
	v.srcs[SrcEnv1] = v.env[0].Level()
	v.srcs[SrcEnv2] = v.env[1].Level()
	v.srcs[SrcEnv3] = v.env[2].Level()
	for i := 0; i < 2; i++ {
		ph := v.lfoPh[i]
		if !p.LFO[i].Retrig {
			ph = s.free[i]
		}
		sh := v.lfoSH[i]
		if !p.LFO[i].Retrig {
			sh = s.freeSH[i]
		}
		v.srcs[SrcLFO1+i] = lfoShape(p.LFO[i].Shape, ph, sh)
		nph := v.lfoPh[i] + s.lfoHz(i)*dt
		if nph >= 1 {
			nph -= math.Floor(nph)
			v.lfoSH[i] = s.rng.Next()
		}
		v.lfoPh[i] = nph
	}
	v.srcs[SrcVel] = v.vel
	v.srcs[SrcNote] = (v.cur - 60) / 24
	v.srcs[SrcRandom] = v.rnd
	for i := range v.mods {
		v.mods[i] = 0
	}
	for _, m := range p.Mod {
		if m.Src > SrcNone && m.Src < numSrc && m.Dst > DstNone && m.Dst < numDst {
			v.mods[m.Dst] += v.srcs[m.Src] * m.Amount
		}
	}
	// Glide.
	if p.Glide > 0 {
		k := 1 - math.Exp(-dt/(p.Glide/3))
		v.cur += (float64(v.pitch) - v.cur) * k
	} else {
		v.cur = float64(v.pitch)
	}
	nyq := s.sr / 2
	for o := 0; o < 2; o++ {
		op := &p.Osc[o]
		semis := v.cur + float64(op.Oct*12+op.Semi) + op.Fine/100 + v.mods[DstOsc1Pitch+o]*24
		f := dsp.MidiToFreq(semis)
		nu := min(MaxUnison, max(1, op.Unison))
		det := math.Max(0, op.Detune*(1+v.mods[DstOsc1Detune+o]))
		norm := 1 / math.Sqrt(float64(nu))
		for u := 0; u < nu; u++ {
			off, pan := 0.0, 0.0
			if nu > 1 {
				x := float64(u)/float64(nu-1)*2 - 1
				off, pan = x*det/2, x*op.Spread
			}
			v.dphi[o][u] = f * math.Exp2(off/1200) / s.sr
			pan = math.Max(-1, math.Min(1, pan+op.Pan))
			gl, gr := dsp.PanGains(pan)
			v.ugl[o][u], v.ugr[o][u] = float32(gl*norm), float32(gr*norm)
		}
		// Highest harmonic must stay below Nyquist at the sharpest unison voice.
		top := f * math.Exp2(det/2400)
		mip := 0
		for mip < wtMips-1 && float64(int(wtSize/2)>>mip)*top > nyq {
			mip++
		}
		v.mip[o] = mip
		v.pos[o] = clamp01(op.Pos + v.mods[DstOsc1Pos+o])
		v.warp[o] = clamp01(op.WarpAmt + v.mods[DstOsc1Warp+o])
		v.bendC[o] = math.Exp2((v.warp[o]*2 - 1) * 3)
		v.syncR[o] = 1 + v.warp[o]*7
		t := s.tabs[min(len(s.tabs)-1, max(0, op.Table))]
		fp := v.pos[o] * (wtFrames - 1)
		f0 := min(int(fp), wtFrames-2)
		v.rowA[o], v.rowB[o] = t.row(f0, mip), t.row(f0+1, mip)
		v.frac[o] = float32(fp - float64(f0))
		lvl := 0.0
		if op.On {
			lvl = clamp01(op.Level + v.mods[DstOsc1Level+o])
		}
		v.lvl[o] = float32(lvl)
	}
	v.sub = float32(clamp01(p.SubLevel + v.mods[DstSub]))
	v.subInc = dsp.MidiToFreq(v.cur+float64(p.Osc[0].Oct*12)-12) / s.sr
	v.nz = float32(clamp01(p.NoiseLevel+v.mods[DstNoise]) * 0.5)
	kt := p.KeyTrack * (v.cur - 60) / 12
	v.cut = math.Min(nyq*0.95, math.Max(20, p.Cutoff*math.Exp2(kt+v.mods[DstCutoff]*6)))
	v.res = math.Min(0.97, clamp01(p.Res+v.mods[DstRes]))
	v.drive = clamp01(p.Drive + v.mods[DstDrive])
	gl, gr := dsp.PanGains(math.Max(-1, math.Min(1, v.mods[DstPan])))
	vol := math.Max(0, 1+v.mods[DstVolume]) * p.Gain * v.vel
	v.pl, v.pr, v.vol = float32(gl), float32(gr), float32(vol)
}

// warpPhase applies the sync, bend or mirror warp to a phase in [0, 1).
func (v *waveVoice) warpPhase(o, warp int, ph float64) float64 {
	switch warp {
	case WarpSync:
		ph *= v.syncR[o]
		ph -= float64(int(ph))
	case WarpBend:
		// Rational curve through (0,0) and (1,1): cheap, smooth, no pow.
		ph = ph / (ph + (1-ph)*v.bendC[o])
	case WarpMirror:
		m := ph * 2
		if m > 1 {
			m = 2 - m
		}
		ph += (m - ph) * v.warp[o]
	}
	return ph
}

// read interpolates osc o's current table rows at phase ph in [0, 1).
func (v *waveVoice) read(o int, ph float64) float32 {
	x := ph * wtSize
	i := int(x)
	if i >= wtSize {
		i = wtSize - 1
	} else if i < 0 {
		i = 0
	}
	fr := float32(x - float64(i))
	a, b := v.rowA[o][i:i+2], v.rowB[o][i:i+2]
	sa := a[0] + fr*(a[1]-a[0])
	sb := b[0] + fr*(b[1]-b[0])
	return sa + v.frac[o]*(sb-sa)
}

// softClip is a cheap tanh approximation, exact at 0 and limited to ±1.
func softClip(x float64) float64 {
	if x > 3 {
		return 1
	} else if x < -3 {
		return -1
	}
	x2 := x * x
	return x * (27 + x2) / (27 + 9*x2)
}

// block renders up to ctrlRate samples of one voice, adding into l and r.
func (s *Wave) block(v *waveVoice, l, r []float32) {
	p := &s.P
	m := len(l)
	bl, br := s.bl[:m], s.br[:m]
	clear(bl)
	clear(br)
	// FM warp reads the other oscillator, so render that one first. If both
	// use FM, osc 2 hears osc 1's previous block (a constant phase offset).
	order := [2]int{0, 1}
	if p.Osc[0].Warp == WarpFM && p.Osc[1].Warp != WarpFM {
		order = [2]int{1, 0}
	}
	for _, o := range order {
		mono := v.mono[o][:m]
		// A silent oscillator still runs if the other one FMs from it.
		modulator := p.Osc[o].On && p.Osc[1-o].Warp == WarpFM
		if v.lvl[o] == 0 && !modulator {
			clear(mono)
			continue
		}
		other := v.mono[1-o][:m]
		acc := s.acc[:m]
		clear(acc)
		nu := min(MaxUnison, max(1, p.Osc[o].Unison))
		warp := p.Osc[o].Warp
		lvl := v.lvl[o]
		for u := 0; u < nu; u++ {
			ph, inc := v.osc[o].ph[u], v.dphi[o][u]
			gl, gr := v.ugl[o][u]*lvl, v.ugr[o][u]*lvl
			for k := 0; k < m; k++ {
				rp := ph
				if warp == WarpFM {
					rp += v.warp[o] * 2 * float64(other[k])
					rp -= math.Floor(rp)
				} else if warp != WarpOff {
					rp = v.warpPhase(o, warp, rp)
				}
				x := v.read(o, rp)
				bl[k] += x * gl
				br[k] += x * gr
				acc[k] += x
				ph += inc
				if ph >= 1 {
					ph -= float64(int(ph))
				}
			}
			v.osc[o].ph[u] = ph
		}
		inv := 1 / float32(nu)
		for k := range mono {
			mono[k] = acc[k] * inv
		}
	}
	mode := dsp.LowPass
	if p.Filter == FiltHP12 {
		mode = dsp.HighPass
	} else if p.Filter == FiltBP {
		mode = dsp.BandPass
	}
	g := 1 + v.drive*8
	gn := 1 / math.Sqrt(g)
	for k := 0; k < m; k++ {
		outL, outR := bl[k], br[k]
		if v.sub > 0 {
			x := s.sine(v.subPh) * v.sub * 0.7
			outL += x
			outR += x
		}
		v.subPh += v.subInc
		if v.subPh >= 1 {
			v.subPh -= float64(int(v.subPh))
		}
		if v.nz > 0 {
			x := float32(v.noise.Next()) * v.nz
			outL += x
			outR += x
		}
		xl, xr := float64(outL), float64(outR)
		if v.drive > 0 {
			xl = softClip(xl*g) * gn
			xr = softClip(xr*g) * gn
		}
		if p.Filter != FiltOff {
			v.fl[0].Mode, v.fr[0].Mode = mode, mode
			xl = v.fl[0].Process(xl, v.cut, v.res, s.sr)
			xr = v.fr[0].Process(xr, v.cut, v.res, s.sr)
			if p.Filter == FiltLP24 {
				v.fl[1].Mode, v.fr[1].Mode = dsp.LowPass, dsp.LowPass
				xl = v.fl[1].Process(xl, v.cut, v.res*0.5, s.sr)
				xr = v.fr[1].Process(xr, v.cut, v.res*0.5, s.sr)
			}
		}
		e := float32(v.env[0].Next(s.sr)) * v.vol
		v.env[1].Next(s.sr)
		v.env[2].Next(s.sr)
		l[k] += float32(xl) * e * v.pl * 1.41
		r[k] += float32(xr) * e * v.pr * 1.41
		if !v.amp().Active() {
			return
		}
	}
}

// sine reads the basic table's first frame (a pure sine).
func (s *Wave) sine(ph float64) float32 {
	row := s.tabs[0].row(0, 0)
	x := ph * wtSize
	i := min(int(x), wtSize-1)
	fr := float32(x - float64(i))
	return row[i] + fr*(row[i+1]-row[i])
}

func (s *Wave) Render(l, r []float32) {
	n := len(l)
	for vi := range s.voices {
		v := &s.voices[vi]
		for k := 0; k < n && v.amp().Active(); {
			if v.ctrl <= 0 {
				s.update(v, ctrlRate)
				v.ctrl = ctrlRate
			}
			m := min(v.ctrl, n-k)
			s.block(v, l[k:k+m], r[k:k+m])
			v.ctrl -= m
			k += m
		}
	}
	for i := range s.free {
		s.free[i] += s.lfoHz(i) * float64(n) / s.sr
		if s.free[i] >= 1 {
			s.free[i] -= math.Floor(s.free[i])
			s.freeSH[i] = s.rng.Next()
		}
	}
}
