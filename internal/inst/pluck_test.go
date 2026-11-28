package inst

import (
	"math"
	"testing"
)

func render(s Instrument, frames int) ([]float32, []float32) {
	l, r := make([]float32, frames), make([]float32, frames)
	s.Render(l, r)
	return l, r
}

func peak(b []float32) float64 {
	var p float64
	for _, v := range b {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

func TestPluckSoundsAndDecays(t *testing.T) {
	s := NewPluck(48000, DefaultPluck())
	if l, _ := render(s, 256); peak(l) != 0 {
		t.Fatal("silent synth produced output")
	}
	s.NoteOn(60, 100)
	l, _ := render(s, 4800)
	if p := peak(l); p < 0.05 || p > 1 {
		t.Fatalf("note peak %v", p)
	}
	s.NoteOff(60)
	render(s, 48000)
	if l, _ := render(s, 256); peak(l) != 0 {
		t.Fatalf("voice still sounding after release: %v", peak(l))
	}
}

func TestPluckVoiceStealing(t *testing.T) {
	s := NewPluck(48000, DefaultPluck())
	for i := 0; i < MaxVoices+4; i++ {
		s.NoteOn(40+i, 100)
	}
	held := map[int]bool{}
	for _, v := range s.voices {
		if v.gated {
			held[v.pitch] = true
		}
	}
	if len(held) != MaxVoices || held[40] || !held[40+MaxVoices+3] {
		t.Fatalf("stealing kept wrong voices: %v", held)
	}
}

func TestPluckNoAllocs(t *testing.T) {
	s := NewPluck(48000, DefaultPluck())
	l, r := make([]float32, 256), make([]float32, 256)
	n := testing.AllocsPerRun(100, func() {
		s.NoteOn(60, 100)
		s.Render(l, r)
		s.NoteOff(60)
	})
	if n != 0 {
		t.Fatalf("%v allocs per block", n)
	}
}
