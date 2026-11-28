package inst

import (
	"math"
	"math/cmplx"
	"testing"
	"time"
)

func TestWavetablesBandLimited(t *testing.T) {
	tabs := Wavetables()
	if len(tabs) != len(WavetableNames) {
		t.Fatalf("%d tables", len(tabs))
	}
	buf := make([]complex128, wtSize)
	for _, w := range tabs {
		for _, f := range []int{0, wtFrames / 2, wtFrames - 1} {
			for mip := 0; mip < wtMips; mip++ {
				row := w.row(f, mip)
				for i := range buf {
					buf[i] = complex(float64(row[i]), 0)
				}
				fft(buf, false)
				limit := (wtSize / 2) >> mip
				if dc := cmplx.Abs(buf[0]) / wtSize; dc > 1e-4 {
					t.Fatalf("%s frame %d mip %d: DC %v", w.Name, f, mip, dc)
				}
				var in, out float64
				for h := 1; h <= wtSize/2; h++ {
					e := cmplx.Abs(buf[h])
					if h <= limit {
						in += e * e
					} else {
						out += e * e
					}
				}
				if in == 0 && mip == 0 {
					t.Fatalf("%s frame %d is silent", w.Name, f)
				}
				if out > 1e-9*math.Max(in, 1) {
					t.Fatalf("%s frame %d mip %d: energy above limit %v of %v", w.Name, f, mip, out, in)
				}
				if row[wtSize] != row[0] {
					t.Fatal("guard sample")
				}
			}
			pk := float32(0)
			for _, v := range w.Frame(f) {
				pk = max(pk, abs32(v))
			}
			if pk < 0.99 || pk > 1.01 {
				t.Fatalf("%s frame %d peak %v", w.Name, f, pk)
			}
		}
	}
	// basic frame 0 is a sine.
	s := tabs[0].Frame(0)
	for i := 0; i < wtSize; i += 37 {
		if d := float64(s[i]) - math.Sin(2*math.Pi*float64(i)/wtSize); math.Abs(d) > 1e-3 {
			t.Fatalf("basic[0] not a sine at %d: %v", i, d)
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// sinePatch is a single sine oscillator, no filter, no modulation.
func sinePatch() WaveParams {
	p := DefaultWave()
	p.Osc[0] = WaveOsc{On: true, Pos: 0, Level: 1, Unison: 1}
	p.Osc[1].On = false
	p.Filter, p.Drive = FiltOff, 0
	p.Mod = [ModSlots]ModSlot{}
	p.Env[0] = EnvParams{0.001, 0.1, 1, 0.05}
	return p
}

func TestWavePitchAndModMatrix(t *testing.T) {
	s := NewWave(48000, 120, sinePatch())
	s.NoteOn(69, 100)
	l, _ := render(s, 24000)
	if c := zeroCross(l[2400:]); c < 391 || c > 401 { // 0.45 s of 440 Hz = 396
		t.Fatalf("A4 crossings %d", c)
	}
	// velocity -> osc1 pitch at +0.5 (12 semitones at full velocity).
	p := sinePatch()
	p.Mod[0] = ModSlot{SrcVel, DstOsc1Pitch, 0.5}
	s = NewWave(48000, 120, p)
	s.NoteOn(69, 127)
	l, _ = render(s, 24000)
	if c := zeroCross(l[2400:]); c < 782 || c > 802 {
		t.Fatalf("modulated crossings %d, want ~792", c)
	}
}

// harmonicPurity renders note at sr and returns the fraction of spectral
// energy that is not at a multiple of the note's frequency (aliasing).
func harmonicPurity(t *testing.T, p WaveParams, note int) float64 {
	s := NewWave(48000, 120, p)
	s.NoteOn(note, 127)
	render(s, 4800)
	l, _ := render(s, 8192)
	f0 := 440 * math.Exp2(float64(note-69)/12)
	n := len(l)
	buf := make([]complex128, n)
	for i, v := range l {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n)) // Hann
		buf[i] = complex(float64(v)*w, 0)
	}
	fft(buf, false)
	var harm, other float64
	for b := 1; b < n/2; b++ {
		hz := float64(b) * 48000 / float64(n)
		e := cmplx.Abs(buf[b])
		e *= e
		k := math.Round(hz / f0)
		if k >= 1 && math.Abs(hz-k*f0) < 4*48000/float64(n) {
			harm += e
		} else {
			other += e
		}
	}
	return other / (harm + other)
}

func TestWaveNoAliasingHighNotes(t *testing.T) {
	p := sinePatch()
	p.Osc[0].Pos = 1 // basic table end: square, the harshest
	for _, note := range []int{84, 96, 103} {
		if a := harmonicPurity(t, p, note); a > 0.002 {
			t.Fatalf("note %d: %.3f%% inharmonic energy", note, a*100)
		}
	}
}

func TestWaveMonoLegato(t *testing.T) {
	p := sinePatch()
	p.Mono = true
	s := NewWave(48000, 120, p)
	s.NoteOn(60, 100)
	render(s, 4800)
	s.NoteOn(72, 100) // legato: same voice, no retrigger
	render(s, 64)
	v := &s.voices[0]
	if v.pitch != 72 || v.age != 1 {
		t.Fatalf("legato pitch %d age %d", v.pitch, v.age)
	}
	for i := 1; i < MaxVoices; i++ {
		if s.voices[i].amp().Active() {
			t.Fatal("mono used a second voice")
		}
	}
	s.NoteOff(72) // back to the held C4
	if v.pitch != 60 || !v.gated {
		t.Fatalf("after release pitch %d gated %v", v.pitch, v.gated)
	}
	s.NoteOff(60)
	render(s, 48000)
	if l, _ := render(s, 256); peak(l) != 0 {
		t.Fatal("mono voice did not end")
	}
}

func TestWaveGlide(t *testing.T) {
	p := sinePatch()
	p.Mono, p.Glide = true, 0.2
	s := NewWave(48000, 120, p)
	s.NoteOn(60, 100)
	render(s, 4800)
	s.NoteOff(60)
	s.NoteOn(72, 100)
	render(s, 2400) // 50 ms into a 200 ms glide
	if c := s.voices[0].cur; c <= 60.5 || c >= 71.5 {
		t.Fatalf("glide pitch %v, want in between", c)
	}
	render(s, 48000)
	if c := s.voices[0].cur; math.Abs(c-72) > 0.01 {
		t.Fatalf("glide did not arrive: %v", c)
	}
}

func TestWaveLFOSync(t *testing.T) {
	p := DefaultWave()
	p.LFO[0].Sync = 5 // 1/4
	s := NewWave(48000, 120, p)
	if hz := s.lfoHz(0); math.Abs(hz-2) > 1e-9 {
		t.Fatalf("1/4 at 120 BPM = %v Hz", hz)
	}
	s.SetTempo(90)
	if hz := s.lfoHz(0); math.Abs(hz-1.5) > 1e-9 {
		t.Fatalf("1/4 at 90 BPM = %v Hz", hz)
	}
}

func TestWaveEveryTableAndWarpSounds(t *testing.T) {
	for tb := range WavetableNames {
		for w := range WarpNames {
			p := DefaultWave()
			p.Osc[0].Table, p.Osc[0].Warp, p.Osc[0].WarpAmt = tb, w, 0.6
			p.Osc[1].Warp, p.Osc[1].WarpAmt = w, 0.4
			s := NewWave(48000, 120, p)
			s.NoteOn(57, 110)
			l, r := render(s, 9600)
			pk := math.Max(peak(l), peak(r))
			if pk < 0.02 || pk > 2 || math.IsNaN(pk) {
				t.Fatalf("table %s warp %s: peak %v", WavetableNames[tb], WarpNames[w], pk)
			}
		}
	}
}

func TestWaveNoAllocs(t *testing.T) {
	p := DefaultWave()
	p.Osc[0].Unison, p.Osc[1].Unison = 8, 8
	s := NewWave(48000, 120, p)
	l, r := make([]float32, 512), make([]float32, 512)
	if n := testing.AllocsPerRun(30, func() {
		s.NoteOn(60, 100)
		s.Render(l, r)
		s.NoteOff(60)
	}); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}

// The heaviest patch (16 voices, 2x8 unison, 24 dB filter, drive) must
// render faster than real time (about 0.4 s per second on a desktop).
func TestWaveWorstCaseRealtime(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("timing test")
	}
	p := DefaultWave()
	p.Osc[0].Unison, p.Osc[1].Unison, p.Osc[0].Warp, p.Osc[0].WarpAmt = 8, 8, WarpBend, 0.5
	s := NewWave(48000, 120, p)
	for n := 0; n < MaxVoices; n++ {
		s.NoteOn(40+n*2, 100)
	}
	l, r := make([]float32, 1024), make([]float32, 1024)
	start := time.Now()
	for i := 0; i < 47; i++ { // ~1 s of audio
		s.Render(l, r)
	}
	el := time.Since(start)
	t.Logf("1 s of worst-case audio in %v", el)
	if el > time.Second {
		t.Fatalf("too slow: %v per second of audio", el)
	}
}
