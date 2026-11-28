package dsp

import (
	"math"
	"testing"
)

const sr = 48000.0

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestMidiToFreq(t *testing.T) {
	if f := MidiToFreq(69); f != 440 {
		t.Fatalf("A4 = %v", f)
	}
	if f := MidiToFreq(60); !near(f, 261.6256, 1e-3) {
		t.Fatalf("C4 = %v", f)
	}
}

func TestPanEqualPower(t *testing.T) {
	for _, p := range []float64{-1, -0.3, 0, 0.5, 1} {
		l, r := PanGains(p)
		if !near(l*l+r*r, 1, 1e-12) {
			t.Fatalf("pan %v: power %v", p, l*l+r*r)
		}
	}
	if l, r := PanGains(-1); !near(l, 1, 1e-12) || !near(r, 0, 1e-12) {
		t.Fatalf("hard left = %v %v", l, r)
	}
}

func TestOscBoundedAndPeriodic(t *testing.T) {
	for _, w := range []Wave{Sine, Saw, Square, Triangle} {
		o := Osc{Wave: w}
		var peak, sum float64
		n := int(sr) // 1 s
		for i := 0; i < n; i++ {
			v := o.Next(440, sr)
			sum += v
			if a := math.Abs(v); a > peak {
				peak = a
			}
		}
		if peak > 1.3 || peak < 0.5 {
			t.Errorf("%v: peak %v out of range", w, peak)
		}
		if mean := sum / float64(n); math.Abs(mean) > 0.05 {
			t.Errorf("%v: DC offset %v", w, mean)
		}
	}
}

func TestSineZeroCrossings(t *testing.T) {
	o := Osc{Wave: Sine}
	prev := o.Next(100, sr)
	crossings := 0
	for i := 1; i < int(sr); i++ {
		v := o.Next(100, sr)
		if (prev < 0) != (v < 0) {
			crossings++
		}
		prev = v
	}
	if crossings < 199 || crossings > 201 {
		t.Fatalf("100 Hz sine: %d crossings in 1 s, want ~200", crossings)
	}
}

func TestADSRStages(t *testing.T) {
	e := ADSR{Attack: 0.01, Decay: 0.05, Sustain: 0.5, Release: 0.1}
	if e.Active() {
		t.Fatal("zero env should be idle")
	}
	e.Gate(sr)
	for i := 0; i < int(0.01*sr)+1; i++ {
		e.Next(sr)
	}
	if e.Stage() != EnvDecay {
		t.Fatalf("after attack: stage %v level %v", e.Stage(), e.Level())
	}
	for i := 0; i < int(0.2*sr); i++ {
		e.Next(sr)
	}
	if e.Stage() != EnvSustain || !near(e.Level(), 0.5, 1e-9) {
		t.Fatalf("sustain: stage %v level %v", e.Stage(), e.Level())
	}
	e.Ungate(sr)
	for i := 0; i < int(0.1*sr)+2; i++ {
		e.Next(sr)
	}
	if e.Active() {
		t.Fatalf("after release: stage %v level %v", e.Stage(), e.Level())
	}
}

func TestADSRZeroAttack(t *testing.T) {
	e := ADSR{Sustain: 1}
	e.Gate(sr)
	if v := e.Next(sr); v != 1 {
		t.Fatalf("instant attack gave %v", v)
	}
}

func rms(f func() float64, n int) float64 {
	var s float64
	for i := 0; i < n; i++ {
		v := f()
		s += v * v
	}
	return math.Sqrt(s / float64(n))
}

func TestSVFLowPassAttenuates(t *testing.T) {
	tone := func(freq float64, mode FilterMode) float64 {
		o := Osc{Wave: Sine}
		f := SVF{Mode: mode}
		// settle
		for i := 0; i < 4800; i++ {
			f.Process(o.Next(freq, sr), 1000, 0, sr)
		}
		return rms(func() float64 { return f.Process(o.Next(freq, sr), 1000, 0, sr) }, 48000)
	}
	in := 1 / math.Sqrt2
	if lo := tone(100, LowPass); !near(lo, in, 0.02) {
		t.Errorf("LP passband rms %v, want ~%v", lo, in)
	}
	if hi := tone(10000, LowPass); hi > in*0.02 {
		t.Errorf("LP stopband rms %v, want < -34 dB", hi)
	}
	if hi := tone(10000, HighPass); !near(hi, in, 0.02) {
		t.Errorf("HP passband rms %v", hi)
	}
}

func TestSVFStableAtExtremes(t *testing.T) {
	f := SVF{}
	o := Osc{Wave: Saw}
	for i := 0; i < 48000; i++ {
		cut := 20 + 20000*math.Abs(math.Sin(float64(i)/500))
		v := f.Process(o.Next(55, sr), cut, 0.98, sr)
		if math.IsNaN(v) || math.Abs(v) > 50 {
			t.Fatalf("unstable at sample %d: %v", i, v)
		}
	}
}

func BenchmarkOscSaw(b *testing.B) {
	o := Osc{Wave: Saw}
	for i := 0; i < b.N; i++ {
		o.Next(220, sr)
	}
}
