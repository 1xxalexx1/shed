package engine

import (
	"testing"

	"github.com/1xxalexx1/shed/internal/seq"
)

// onsets runs e for frames frames in blocks of bs and returns the frames
// where output starts after silence, with each onset's peak.
func onsets(e *Engine, frames, bs int) (at []int, peaks []float32) {
	l, r := make([]float32, bs), make([]float32, bs)
	silent := 0
	for f := 0; f < frames; f += bs {
		e.Process(l, r)
		for i, v := range l {
			if v != 0 && silent > 200 {
				at = append(at, f+i)
				peaks = append(peaks, 0)
			}
			if v == 0 {
				silent++
			} else {
				silent = 0
				if len(peaks) > 0 {
					peaks[len(peaks)-1] = max(peaks[len(peaks)-1], abs32(v))
				}
			}
		}
	}
	return
}

func clickSong() *Song {
	return &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Master: 1, Beats: 3}
}

func TestMetronomeOnBeats(t *testing.T) {
	for _, bs := range []int{64, 256, 1000} {
		e := New(sr, clickSong())
		e.SetMetronome(true)
		e.Play()
		// Frame 0's click has no silence before it, so it isn't counted.
		at, pk := onsets(e, sr*2, bs)
		want := []int{24000, 48000, 72000}
		if len(at) != 3 {
			t.Fatalf("bs %d: onsets %v", bs, at)
		}
		for i := range want {
			if at[i] != want[i] {
				t.Fatalf("bs %d: onsets %v want %v", bs, at, want)
			}
		}
		// 3/4: beat 3 (frame 72000) starts a bar, so it's the accent.
		if !(pk[2] > pk[0] && pk[2] > pk[1]) {
			t.Fatalf("accent peaks %v", pk)
		}
	}
	e := New(sr, clickSong())
	e.Play()
	if at, _ := onsets(e, sr*2, 256); len(at) != 0 {
		t.Fatal("clicked with the metronome off")
	}
}

func TestCountIn(t *testing.T) {
	e := New(sr, clickSong())
	e.SetMetronome(true)
	e.PlayCountIn(1) // 3 beats of 24000 frames
	if e.Playing() || e.CountIn() != 72000 {
		t.Fatalf("playing %v countin %d", e.Playing(), e.CountIn())
	}
	at, _ := onsets(e, 72000+500, 300)
	// Count clicks at 24000 and 48000 (0 has no silence before it), song
	// click at 72000.
	if len(at) != 3 || at[0] != 24000 || at[1] != 48000 || at[2] != 72000 {
		t.Fatalf("onsets %v", at)
	}
	if !e.Playing() || e.CountIn() != 0 {
		t.Fatal("transport did not start after the count")
	}
	// 72000+500 rounded up to whole 300-frame blocks = 72600 frames run.
	if p := e.Position(); p != 600 {
		t.Fatalf("position %d after count-in, want 600", p)
	}
	e.PlayCountIn(2)
	e.Stop()
	if e.CountIn() != 0 || e.Playing() {
		t.Fatal("stop did not cancel the count-in")
	}
}

func TestMetronomeNoAllocs(t *testing.T) {
	e := New(sr, clickSong())
	e.SetMetronome(true)
	e.PlayCountIn(1)
	l, r := make([]float32, 256), make([]float32, 256)
	if n := testing.AllocsPerRun(500, func() { e.Process(l, r) }); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}
