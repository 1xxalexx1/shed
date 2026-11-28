package inst

import (
	"math"
	"testing"
)

func TestAllSynthsSoundReleaseAndDontAllocate(t *testing.T) {
	synths := map[string]func() Instrument{
		"pluck": func() Instrument { return NewPluck(48000, DefaultPluck()) },
		"pad":   func() Instrument { return NewPad(48000, DefaultPad()) },
		"fm":    func() Instrument { return NewFM(48000, DefaultFM()) },
	}
	for name, mk := range synths {
		s := mk()
		s.NoteOn(60, 110)
		s.NoteOn(64, 110)
		l, r := render(s, 48000)
		if p := peak(l); p < 0.05 || p > 1.5 {
			t.Errorf("%s: peak %v", name, p)
		}
		for _, v := range l {
			if math.IsNaN(float64(v)) {
				t.Fatalf("%s: NaN", name)
			}
		}
		_ = r
		s.AllOff()
		render(s, 48000*4)
		if l, _ := render(s, 1024); peak(l) > 1e-4 {
			t.Errorf("%s: still sounding after release: %v", name, peak(l))
		}
		bl, br := make([]float32, 256), make([]float32, 256)
		if n := testing.AllocsPerRun(50, func() { s.NoteOn(62, 90); s.Render(bl, br); s.NoteOff(62) }); n != 0 {
			t.Errorf("%s: %v allocs", name, n)
		}
	}
}

func TestPadIsStereo(t *testing.T) {
	s := NewPad(48000, DefaultPad())
	s.NoteOn(60, 100)
	l, r := render(s, 48000)
	diff := 0.0
	for i := range l {
		diff = math.Max(diff, math.Abs(float64(l[i]-r[i])))
	}
	if diff < 1e-3 {
		t.Fatal("chorus produced no stereo difference")
	}
}

func TestFMIndexAddsHarmonics(t *testing.T) {
	// With index 0 FM is a pure sine: zero crossings ~2 per cycle.
	cross := func(index float64) int {
		p := DefaultFM()
		p.Index, p.IndexSus, p.Sustain = index, 1, 1
		s := NewFM(48000, p)
		s.NoteOn(57, 127) // 220 Hz
		l, _ := render(s, 48000)
		c := 0
		for i := 1; i < len(l); i++ {
			if (l[i-1] < 0) != (l[i] < 0) {
				c++
			}
		}
		return c
	}
	pure, rich := cross(0), cross(6)
	if pure < 430 || pure > 450 {
		t.Fatalf("index 0: %d crossings, want ~440", pure)
	}
	if rich <= pure {
		t.Fatalf("index 6 should add harmonics: %d vs %d crossings", rich, pure)
	}
}
