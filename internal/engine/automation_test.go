package engine

import (
	"math"
	"testing"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestAutoValue(t *testing.T) {
	pts := []AutoPoint{{0, -12}, {960, 0}, {1920, 0}}
	for _, c := range []struct {
		tick int64
		want float64
	}{{-5, -12}, {0, -12}, {480, -6}, {960, 0}, {5000, 0}} {
		if v, _ := AutoValue(pts, c.tick); math.Abs(v-c.want) > 1e-9 {
			t.Errorf("tick %d: %v want %v", c.tick, v, c.want)
		}
	}
	if _, ok := AutoValue(nil, 0); ok {
		t.Fatal("empty curve reported a value")
	}
}

// dc is an instrument that outputs a constant 0.5 on both channels.
type dc struct{ inst.None }

func (dc) Render(l, r []float32) {
	for i := range l {
		l[i], r[i] = 0.5, 0.5
	}
}

func TestVolumeAutomationRamps(t *testing.T) {
	tr := NewTrack(dc{}, nil)
	s := &Song{Timing: seq.Timing{BPM: 120, SampleRate: 48000}, Master: 1, Tracks: []*Track{tr}}
	e := New(48000, s)
	// Silent at the start, unity one beat later.
	tr.VolAuto = []AutoPoint{{0, -120}, {seq.PPQ, 0}}
	e.Play()
	l, r := make([]float32, 256), make([]float32, 256)
	e.Process(l, r)
	if l[255] > 0.01 {
		t.Fatalf("start of the fade is not quiet: %v", l[255])
	}
	beat := 24000 // frames per beat at 120 BPM
	var last float32
	for f := 256; f < beat+1024; f += 256 {
		e.Process(l, r)
		for i := 1; i < len(l); i++ {
			if d := l[i] - l[i-1]; d < -1e-6 || d > 0.01 {
				t.Fatalf("frame %d: jump %v", f+i, d)
			}
		}
		last = l[255]
	}
	if math.Abs(float64(last)-0.5) > 0.01 {
		t.Fatalf("end of fade %v, want 0.5", last)
	}
}

func TestLoadIsMeasured(t *testing.T) {
	e := New(48000, &Song{Timing: seq.Timing{BPM: 120, SampleRate: 48000}, Master: 1, Tracks: []*Track{NewTrack(dc{}, nil)}})
	e.Process(make([]float32, 512), make([]float32, 512))
	if v := e.TakeLoad(); v <= 0 || v > 1 {
		t.Fatalf("load %v", v)
	}
	if e.TakeLoad() != 0 {
		t.Fatal("TakeLoad did not reset")
	}
}
