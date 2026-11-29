package fx

import (
	"math"
	"testing"

	"github.com/1xxalexx1/shed/internal/dsp"
)

const sr = 48000.0

func sine(freq float64, n int, amp float64) ([]float32, []float32) {
	l, r := make([]float32, n), make([]float32, n)
	o := dsp.Osc{Wave: dsp.Sine}
	for i := range l {
		v := float32(amp * o.Next(freq, sr))
		l[i], r[i] = v, v
	}
	return l, r
}

func rms(b []float32) float64 {
	var s float64
	for _, v := range b {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(b)))
}

func TestEveryEffectBoundedNoAllocs(t *testing.T) {
	for _, typ := range Types() {
		spec, _ := Lookup(typ)
		e := spec.Build(sr, 120, nil)
		if e.Kind() != typ {
			t.Errorf("%s: Kind() = %q", typ, e.Kind())
		}
		l, r := sine(220, 4800, 0.5)
		e.Process(l, r)
		for i := range l {
			if math.IsNaN(float64(l[i])) || math.Abs(float64(l[i])) > 4 {
				t.Fatalf("%s: sample %d = %v", typ, i, l[i])
			}
		}
		bl, br := make([]float32, 256), make([]float32, 256)
		vals := spec.Defaults()
		if n := testing.AllocsPerRun(50, func() { e.SetParams(vals); e.Process(bl, br) }); n != 0 {
			t.Errorf("%s: %v allocs", typ, n)
		}
		for _, p := range spec.Params {
			if p.Default < p.Min || p.Default > p.Max {
				t.Errorf("%s.%s default out of range", typ, p.Name)
			}
		}
	}
	if len(Types()) != 7 {
		t.Fatalf("types = %v", Types())
	}
}

func TestDelayTempoSynced(t *testing.T) {
	spec, _ := Lookup("delay")
	v := spec.Defaults()
	v[0], v[1], v[2] = 1, 0, 1 // one beat, no feedback, full wet
	e := spec.Build(sr, 120, v)
	n := 48000
	l, r := make([]float32, n), make([]float32, n)
	l[0], r[0] = 1, 1
	e.Process(l, r)
	// One beat at 120 BPM = 24000 samples.
	if l[24000] < 0.9 || l[23999] != 0 {
		t.Fatalf("echo not at 24000: %v %v", l[23999], l[24000])
	}
}

func TestCompReducesLoudSignal(t *testing.T) {
	spec, _ := Lookup("comp")
	v := spec.Defaults()
	v[4] = 0 // no makeup
	e := spec.Build(sr, 120, v)
	l, r := sine(220, 48000, 0.9)
	in := rms(l[24000:])
	e.Process(l, r)
	if out := rms(l[24000:]); out > in*0.6 {
		t.Fatalf("comp: rms %v -> %v", in, out)
	}
}

func TestEQShelves(t *testing.T) {
	spec, _ := Lookup("eq3")
	v := spec.Defaults()
	v[0] = 12
	e := spec.Build(sr, 120, v)
	l, r := sine(50, 48000, 0.1)
	in := rms(l[24000:])
	e.Process(l, r)
	if g := 20 * math.Log10(rms(l[24000:])/in); math.Abs(g-12) > 1 {
		t.Fatalf("low shelf gain at 50 Hz = %.2f dB, want ~12", g)
	}
}

func TestReverbTailDecays(t *testing.T) {
	spec, _ := Lookup("reverb")
	e := spec.Build(sr, 120, nil)
	l, r := make([]float32, 256), make([]float32, 256)
	l[0], r[0] = 1, 1
	e.Process(l, r)
	var early, late float64
	for blk := 0; blk < 48000*8/256; blk++ {
		clear(l)
		clear(r)
		e.Process(l, r)
		if blk < 100 {
			early += rms(l)
		}
		if blk > 48000*7/256 {
			late = math.Max(late, rms(l))
		}
	}
	if early == 0 {
		t.Fatal("no reverb tail")
	}
	if late > 1e-4 {
		t.Fatalf("tail still %v after 7 s", late)
	}
}

func TestParamFormatAndClamp(t *testing.T) {
	spec, _ := Lookup("filter")
	if s := spec.Params[0].Format(1); s != "high-pass" {
		t.Fatalf("enum format %q", s)
	}
	if v := spec.Params[1].Clamp(99999); v != 20000 {
		t.Fatalf("clamp %v", v)
	}
	if s := spec.Params[1].Format(2000); s != "2000 Hz" {
		t.Fatalf("format %q", s)
	}
	dl, _ := Lookup("delay")
	if s := dl.Params[0].Format(0.75); s != "0.75 beats" {
		t.Fatalf("format %q", s)
	}
}

func TestChorusWidensAndMixZeroIsDry(t *testing.T) {
	s, _ := Lookup("chorus")
	sig := func() ([]float32, []float32) {
		l, r := make([]float32, 4800), make([]float32, 4800)
		for i := range l {
			v := float32(math.Sin(float64(i) * 2 * math.Pi * 220 / 48000))
			l[i], r[i] = v, v
		}
		return l, r
	}
	v := s.Defaults()
	e := s.Build(48000, 120, v)
	l, r := sig()
	e.Process(l, r)
	diff := 0.0
	for i := 2400; i < len(l); i++ {
		diff += math.Abs(float64(l[i] - r[i]))
	}
	if diff < 1 {
		t.Fatalf("mono in stayed mono out (diff %v)", diff)
	}
	v[3] = 0 // mix
	e = s.Build(48000, 120, v)
	l, r = sig()
	l0 := append([]float32(nil), l...)
	e.Process(l, r)
	for i := range l {
		if l[i] != l0[i] {
			t.Fatalf("mix 0 changed sample %d", i)
		}
	}
}
