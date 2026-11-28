package project

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestAudioTrackRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "vox.wav")
	writeTone(t, src, 330) // 0.5 s at 44.1 kHz
	dir := filepath.Join(tmp, "a.shed")
	p := NewStarter("a")
	tr, err := NewTrack("audio", "Vox")
	if err != nil {
		t.Fatal(err)
	}
	rel, err := p.ImportSample(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	n := p.SampleTicks(rel)
	if want := int64(math.Ceil(0.5 * 100 / 60 * seq.PPQ)); n != want {
		t.Fatalf("sample ticks %d want %d", n, want)
	}
	tr.Clips = []Clip{{Start: seq.PPQ * 4, Length: n, Audio: rel}}
	p.Tracks = append(p.Tracks, tr)
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	q, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Warnings) != 0 || q.Tracks[3].Clips[0].Audio != rel {
		t.Fatalf("loaded %+v warnings %v", q.Tracks[3].Clips, q.Warnings)
	}
	song, err := q.BuildSong(48000)
	if err != nil {
		t.Fatal(err)
	}
	if len(song.Tracks[3].Audio) != 1 || len(song.Tracks[3].Events) != 0 {
		t.Fatal("audio clip not built")
	}
	for i := range song.Tracks[:3] {
		song.Tracks[i].Mute = true
	}
	var before, during float64
	frame := int64(0)
	bar := song.Timing.TickToFrame(seq.PPQ * 4)
	engine.RenderOffline(48000, song, engine.RenderOptions{End: seq.PPQ * 8}, func(l, r []float32) error {
		for _, v := range l {
			a := math.Abs(float64(v))
			if frame < bar {
				before = math.Max(before, a)
			} else {
				during = math.Max(during, a)
			}
			frame++
		}
		return nil
	})
	if before != 0 || during < 0.3 {
		t.Fatalf("before %v during %v", before, during)
	}
	// Save-as copies clip audio.
	dir2 := filepath.Join(tmp, "b.shed")
	if err := q.Save(dir2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, rel)); err != nil {
		t.Fatal("audio clip file not copied")
	}
	// Bad clips are rejected.
	q.Tracks[3].Clips[0].Pattern = "beat1"
	if q.Validate() == nil {
		t.Fatal("audio clip with a pattern accepted")
	}
	q.Tracks[3].Clips[0].Pattern = ""
	q.Tracks[1].Clips[0].Audio = rel
	if q.Validate() == nil {
		t.Fatal("audio on a synth track accepted")
	}
}
