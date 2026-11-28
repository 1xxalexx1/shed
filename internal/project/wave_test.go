package project

import (
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestWavePresetsRoundTripAndSound(t *testing.T) {
	for _, pr := range Presets("wave") {
		p := NewStarter("w")
		tr, err := NewTrack("wave", "Lead")
		if err != nil {
			t.Fatal(err)
		}
		pr.Apply(&tr)
		tr.Clips = []Clip{{Start: 0, Length: seq.PPQ * 8, Pattern: "chords1"}}
		p.Tracks = append(p.Tracks, tr)
		dir := filepath.Join(t.TempDir(), "w.shed")
		if err := p.Save(dir); err != nil {
			t.Fatalf("%s: %v", pr.Name, err)
		}
		q, err := Load(dir)
		if err != nil {
			t.Fatalf("%s: %v", pr.Name, err)
		}
		a, _ := p.Tracks[3].Wave.Params()
		b, _ := q.Tracks[3].Wave.Params()
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: round trip changed the patch\n%+v\n%+v", pr.Name, a, b)
		}
		if n := len(q.Tracks[3].Params()); n != 80 {
			t.Fatalf("%s: %d panel params", pr.Name, n)
		}
		song, err := q.BuildSong(48000)
		if err != nil {
			t.Fatal(err)
		}
		for i := range song.Tracks[:3] {
			song.Tracks[i].Mute = true
		}
		var pk float64
		engine.RenderOffline(48000, song, engine.RenderOptions{End: seq.PPQ * 8}, func(l, r []float32) error {
			for i := range l {
				pk = math.Max(pk, math.Max(math.Abs(float64(l[i])), math.Abs(float64(r[i]))))
			}
			return nil
		})
		if pk < 0.05 || pk > 1.5 || math.IsNaN(pk) {
			t.Fatalf("%s: peak %v", pr.Name, pk)
		}
		t.Logf("%-14s peak %.2f", pr.Name, pk)
	}
}

func TestWaveBadNames(t *testing.T) {
	tr, _ := NewTrack("wave", "x")
	tr.Wave.Osc[0].Table = "nope"
	if _, err := tr.Wave.Params(); err == nil || !strings.Contains(err.Error(), "wavetable") {
		t.Fatalf("err %v", err)
	}
	tr, _ = NewTrack("wave", "x")
	tr.Wave.Mod[0].Dest = "everything"
	if _, err := tr.Wave.Params(); err == nil {
		t.Fatal("accepted bad mod destination")
	}
	tr, _ = NewTrack("wave", "x")
	tr.Wave.Osc = tr.Wave.Osc[:1]
	if _, err := tr.Wave.Params(); err == nil {
		t.Fatal("accepted one oscillator")
	}
}
