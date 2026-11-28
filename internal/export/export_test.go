package export_test

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/export"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/wav"
)

func TestStemsSumToMix(t *testing.T) {
	dir := t.TempDir()
	p := project.NewStarter("x")
	build := func() (*engine.Song, error) { return p.BuildSong(48000) }
	o := export.Options{Rate: 48000, Format: wav.Float32, End: seq.PPQ * 8, MaxTail: 0}
	song, _ := build()
	mixPath := filepath.Join(dir, "mix.wav")
	if _, err := export.WAV(mixPath, song, o); err != nil {
		t.Fatal(err)
	}
	names := []string{"Drums", "Bass", "Keys"}
	files, err := export.Stems(filepath.Join(dir, "stems"), names, build, o)
	if err != nil || len(files) != 3 {
		t.Fatalf("stems: %v %v", files, err)
	}
	if filepath.Base(files[1]) != "02-bass.wav" {
		t.Fatalf("name %s", files[1])
	}
	mix, _ := wav.ReadFile(mixPath)
	master := float32(dsp.DbToGain(p.MasterDB))
	var stems []*wav.Audio
	for _, f := range files {
		a, err := wav.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		stems = append(stems, a)
	}
	var maxErr float64
	for i := 0; i < mix.Frames(); i++ {
		var sum float32
		for _, s := range stems {
			if i < s.Frames() {
				sum += s.L[i]
			}
		}
		maxErr = math.Max(maxErr, math.Abs(float64(sum*master-mix.L[i])))
	}
	if maxErr > 1e-5 {
		t.Fatalf("stems don't sum to mix: max error %v", maxErr)
	}
}

func TestStemName(t *testing.T) {
	for in, want := range map[string]string{"Bass": "01-bass.wav", "Lead  Line!": "01-lead-line.wav", "???": "01-track.wav"} {
		if got := export.StemName(0, in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
