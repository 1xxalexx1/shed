package engine

import (
	"math"
	"testing"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

func ramp(n int) []float32 {
	b := make([]float32, n)
	for i := range b {
		b[i] = float32(i) / float32(n)
	}
	return b
}

func TestAudioClipPlaysAtPosition(t *testing.T) {
	// 120 BPM at 48 kHz: one tick = 25 frames. Clip at beat 1 for one beat,
	// starting half a beat into a ramp recorded at 24 kHz.
	data := ramp(48000)
	tr := NewTrack(inst.None{}, nil)
	tr.Audio = []AudioClip{{Start: seq.PPQ, Len: seq.PPQ, Offset: seq.PPQ / 2, L: data, R: data, Rate: 24000}}
	s := &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{tr}, Master: 1}
	e := New(sr, s)
	e.Play()
	out := make([]float32, sr*2)
	r := make([]float32, sr*2)
	for i := 0; i < len(out); i += 333 {
		n := min(333, len(out)-i)
		e.Process(out[i:i+n], r[i:i+n])
	}
	beat := 24000
	if out[beat-1] != 0 || out[2*beat+10] != 0 {
		t.Fatal("sound outside the clip")
	}
	// Mid-clip, frame beat+6000: source = (6000 + 12000) * 0.5 = 9000 of 48000.
	want := 9000.0 / 48000 // centre pan is unity gain
	if got := float64(out[beat+6000]); math.Abs(got-want) > 1e-3 {
		t.Fatalf("sample %v want %v", got, want)
	}
	// Edge fades.
	if out[beat] != 0 || out[beat+48] >= out[beat+200] {
		t.Fatalf("no fade-in: %v %v", out[beat], out[beat+48])
	}
}

func TestAudioClipStartsMidway(t *testing.T) {
	data := ramp(48000)
	tr := NewTrack(inst.None{}, nil)
	tr.Audio = []AudioClip{{Start: 0, Len: seq.PPQ * 4, L: data, R: data, Rate: sr}}
	s := &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{tr}, Master: 1}
	e := New(sr, s)
	e.Locate(30000)
	e.Play()
	l, r := make([]float32, 64), make([]float32, 64)
	e.Process(l, r)
	if math.Abs(float64(l[0])-30000.0/48000) > 1e-4 {
		t.Fatalf("located playback started at %v", l[0])
	}
	if n := testing.AllocsPerRun(100, func() { e.Process(l, r) }); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}
