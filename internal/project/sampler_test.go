package project

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/wav"
)

func writeTone(t *testing.T, path string, freq float64) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	e, _ := wav.NewEncoder(f, 44100, wav.PCM16)
	n := 22050
	l := make([]float32, n)
	for i := range l {
		l[i] = float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/44100))
	}
	e.Write(l, l)
	e.Close()
}

func TestSamplerTrackEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "tone.wav")
	writeTone(t, src, 440)
	dir := filepath.Join(tmp, "s.shed")

	p := NewStarter("s")
	tr, _ := NewTrack("sampler", "Vox")
	rel, err := p.ImportSample(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	if rel != "samples/tone.wav" {
		t.Fatalf("rel = %q", rel)
	}
	tr.Sampler.File = rel
	tr.Clips = []Clip{{Start: 0, Length: seq.PPQ * 4, Pattern: "chords1"}}
	p.Tracks = append(p.Tracks, tr)
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}

	q, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Warnings) != 0 || q.Samples[rel] == nil {
		t.Fatalf("warnings %v", q.Warnings)
	}
	song, err := q.BuildSong(48000)
	if err != nil {
		t.Fatal(err)
	}
	for i := range song.Tracks[:3] {
		song.Tracks[i].Mute = true
	}
	var pk float64
	engine.RenderOffline(48000, song, engine.RenderOptions{End: seq.PPQ * 2}, func(l, r []float32) error {
		for _, v := range l {
			pk = math.Max(pk, math.Abs(float64(v)))
		}
		return nil
	})
	if pk < 0.05 {
		t.Fatalf("sampler track silent (peak %v)", pk)
	}

	// Same file again: reused. Different file, same name: renamed.
	if again, _ := q.ImportSample(dir, src); again != rel {
		t.Fatalf("reimport gave %q", again)
	}
	writeTone(t, src, 880)
	if other, _ := q.ImportSample(dir, src); other != "samples/tone-1.wav" {
		t.Fatalf("clash gave %q", other)
	}

	// Save-as carries the sample along.
	dir2 := filepath.Join(tmp, "copy.shed")
	if err := q.Save(dir2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, rel)); err != nil {
		t.Fatal("save-as did not copy the sample")
	}

	// Missing sample: project still opens, with a warning.
	os.Remove(filepath.Join(dir2, rel))
	r, err := Load(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "silent") {
		t.Fatalf("warnings %v", r.Warnings)
	}
	if _, err := r.BuildSong(48000); err != nil {
		t.Fatal(err)
	}
}

func TestImportRejectsNonWAV(t *testing.T) {
	src := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(src, []byte("not audio"), 0o644)
	if _, err := NewStarter("x").ImportSample(t.TempDir(), src); err == nil {
		t.Fatal("imported a text file")
	}
}
