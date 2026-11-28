package inst

import (
	"math"
	"testing"
)

func ramp(n int, rate float64) *Sample {
	l := make([]float32, n)
	for i := range l {
		l[i] = float32(math.Sin(2 * math.Pi * 440 * float64(i) / rate))
	}
	return &Sample{L: l, R: l, Rate: rate}
}

func zeroCross(b []float32) int {
	c := 0
	for i := 1; i < len(b); i++ {
		if (b[i-1] < 0) != (b[i] < 0) {
			c++
		}
	}
	return c
}

func TestSamplerPitchAndRate(t *testing.T) {
	// A 440 Hz sample recorded at 24 kHz played on a 48 kHz engine must
	// still be 440 Hz at the root note, and 880 Hz an octave up.
	smp := ramp(48000, 24000)
	for _, tc := range []struct {
		note int
		want int
	}{{60, 440}, {72, 880}} {
		p := DefaultSampler()
		s := NewSampler(48000, p, smp)
		s.NoteOn(tc.note, 127)
		l, _ := render(s, 24000) // 0.5 s
		c := zeroCross(l)
		if c < tc.want-6 || c > tc.want+6 {
			t.Fatalf("note %d: %d crossings in 0.5 s, want ~%d", tc.note, c, tc.want)
		}
	}
}

func TestSamplerOneShotIgnoresPitch(t *testing.T) {
	p := DefaultSampler()
	p.Chromatic = false
	s := NewSampler(48000, p, ramp(48000, 48000))
	s.NoteOn(84, 127)
	l, _ := render(s, 24000)
	if c := zeroCross(l); c < 434 || c > 446 {
		t.Fatalf("one-shot crossings %d, want ~440", c)
	}
}

func TestSamplerEndsAndLoops(t *testing.T) {
	smp := ramp(4800, 48000) // 0.1 s
	s := NewSampler(48000, DefaultSampler(), smp)
	s.NoteOn(60, 100)
	render(s, 9600)
	if l, _ := render(s, 256); peak(l) != 0 {
		t.Fatal("one-pass sample did not stop at its end")
	}
	p := DefaultSampler()
	p.Loop, p.LoopStart, p.LoopEnd = true, 0.25, 0.75
	s = NewSampler(48000, p, smp)
	s.NoteOn(60, 100)
	render(s, 48000)
	if l, _ := render(s, 256); peak(l) == 0 {
		t.Fatal("looping sample went silent")
	}
}

func TestSamplerNilAndNoAllocs(t *testing.T) {
	s := NewSampler(48000, DefaultSampler(), nil)
	s.NoteOn(60, 100)
	if l, _ := render(s, 256); peak(l) != 0 {
		t.Fatal("nil sample made sound")
	}
	s = NewSampler(48000, DefaultSampler(), ramp(48000, 48000))
	l, r := make([]float32, 256), make([]float32, 256)
	if n := testing.AllocsPerRun(50, func() { s.NoteOn(60, 90); s.Render(l, r); s.NoteOff(60) }); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}
