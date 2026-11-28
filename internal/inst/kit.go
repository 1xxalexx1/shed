package inst

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

// Piece identifies a kit row.
type Piece int

const (
	Kick Piece = iota
	Snare
	Clap
	Hat
	OpenHat
	TomLow
	TomHigh
	NumPieces
)

// PieceInfo names each piece and its General MIDI drum note.
var PieceInfo = [NumPieces]struct {
	Name  string
	Label string
	Note  int
}{
	{"kick", "Kick", 36},
	{"snare", "Snare", 38},
	{"clap", "Clap", 39},
	{"hat", "Hat", 42},
	{"ohat", "Open hat", 46},
	{"tomlo", "Tom low", 45},
	{"tomhi", "Tom high", 50},
}

// PieceForNote maps a MIDI note to a piece, or -1.
func PieceForNote(note int) Piece {
	for i, p := range PieceInfo {
		if p.Note == note {
			return Piece(i)
		}
	}
	return -1
}

// PieceParams are the per-row controls.
type PieceParams struct {
	Tune  float64 // semitones
	Decay float64 // multiplier on the piece's natural decay, 0.1..4
	Level float64 // linear
	Mute  bool
}

// KitParams holds every row.
type KitParams struct {
	Pieces [NumPieces]PieceParams
	Gain   float64
}

// DefaultKit is a punchy, slightly dry kit.
func DefaultKit() KitParams {
	k := KitParams{Gain: 0.8}
	lv := [NumPieces]float64{1, 0.7, 0.6, 0.35, 0.3, 0.6, 0.55}
	for i := range k.Pieces {
		k.Pieces[i] = PieceParams{Decay: 1, Level: lv[i]}
	}
	return k
}

type drumVoice struct {
	on    bool
	t     int     // samples since trigger
	vel   float64 // 0..1
	phase float64
	amp   float64 // body envelope level
	namp  float64 // noise envelope level
	noise dsp.Noise
	f1    dsp.SVF
	f2    dsp.SVF
}

// Kit is a synthesized drum machine. Each piece is one voice; retriggering
// restarts it, and the closed hat chokes the open hat.
type Kit struct {
	P      KitParams
	sr     float64
	voices [NumPieces]drumVoice
}

// NewKit returns a kit at sample rate sr.
func NewKit(sr float64, p KitParams) *Kit {
	k := &Kit{P: p, sr: sr}
	for i := range k.voices {
		k.voices[i].noise = dsp.NewNoise(uint32(1234567 + i*7919))
	}
	return k
}

func (k *Kit) NoteOn(pitch, vel int) {
	pc := PieceForNote(pitch)
	if pc < 0 || k.P.Pieces[pc].Mute {
		return
	}
	v := &k.voices[pc]
	seed := v.noise
	*v = drumVoice{on: true, vel: float64(vel) / 127, amp: 1, namp: 1, noise: seed}
	switch pc {
	case Kick, TomLow, TomHigh:
		v.namp = 0
	case Clap, Hat, OpenHat:
		v.amp = 0
	}
	switch pc {
	case Snare:
		v.f1.Mode = dsp.HighPass
	case Clap:
		v.f1.Mode = dsp.BandPass
	case Hat, OpenHat:
		v.f1.Mode, v.f2.Mode = dsp.HighPass, dsp.BandPass
	}
	if pc == Hat {
		k.voices[OpenHat].on = false
	}
}

// Drums are one-shots: note-offs are ignored.
func (k *Kit) NoteOff(int) {}
func (k *Kit) AllOff()     {}

// decayK returns the per-sample multiplier for a ~60 dB fall over secs.
func decayK(secs, sr float64) float64 { return math.Exp(math.Log(0.001) / (secs * sr)) }

func (k *Kit) Render(l, r []float32) {
	sr := k.sr
	for pc := Piece(0); pc < NumPieces; pc++ {
		v := &k.voices[pc]
		if !v.on {
			continue
		}
		pp := &k.P.Pieces[pc]
		tune := math.Exp2(pp.Tune / 12)
		dec := math.Min(math.Max(pp.Decay, 0.1), 4)
		g := pp.Level * k.P.Gain * v.vel
		var ka, kn float64 // per-sample decay for body and noise
		switch pc {
		case Kick:
			ka = decayK(0.45*dec, sr)
		case Snare:
			ka, kn = decayK(0.12*dec, sr), decayK(0.22*dec, sr)
		case Clap:
			kn = decayK(0.3*dec, sr)
		case Hat:
			kn = decayK(0.06*dec, sr)
		case OpenHat:
			kn = decayK(0.45*dec, sr)
		case TomLow, TomHigh:
			ka = decayK(0.35*dec, sr)
		}
		for n := range l {
			t := float64(v.t) / sr
			var x float64
			switch pc {
			case Kick:
				// Pitch sweeps 160 -> 48 Hz; short click on top.
				f := (48 + 112*math.Exp(-t*28)) * tune
				v.phase += f / sr
				x = math.Sin(2*math.Pi*v.phase) * v.amp
				if v.t < int(0.002*sr) {
					x += 0.3 * v.noise.Next() * (1 - t/0.002)
				}
			case Snare:
				f := (190 + 60*math.Exp(-t*40)) * tune
				v.phase += f / sr
				x = 0.55*math.Sin(2*math.Pi*v.phase)*v.amp +
					0.6*v.f1.Process(v.noise.Next(), 1800*tune, 0.1, sr)*v.namp
			case Clap:
				// Three quick bursts, then a tail.
				burst := 1.0
				if ms := t * 1000; ms < 30 {
					burst = math.Exp(-math.Mod(ms, 10) / 2.5)
				}
				x = 1.4 * v.f1.Process(v.noise.Next(), 1200*tune, 0.35, sr) * v.namp * burst
			case Hat, OpenHat:
				h := v.f1.Process(v.noise.Next(), 7000*tune, 0.2, sr)
				x = 0.9 * v.f2.Process(h, 10000*tune, 0.3, sr) * v.namp
			case TomLow, TomHigh:
				base := 95.0
				if pc == TomHigh {
					base = 150
				}
				f := (base + base*0.6*math.Exp(-t*18)) * tune
				v.phase += f / sr
				x = math.Sin(2*math.Pi*v.phase) * v.amp
			}
			v.amp *= ka
			v.namp *= kn
			if v.phase >= 1 {
				v.phase -= math.Floor(v.phase)
			}
			out := float32(x * g)
			l[n] += out
			r[n] += out
			v.t++
			if v.amp < 0.001 && v.namp < 0.001 {
				v.on = false
				break
			}
		}
	}
}
