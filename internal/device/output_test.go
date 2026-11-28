package device

import (
	"testing"
	"time"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestNullOutputDrivesEngine(t *testing.T) {
	pat := &seq.Pattern{Len: seq.PPQ, Notes: []seq.Note{{Len: seq.PPQ / 2, Pitch: 60, Vel: 100}}}
	tr := engine.NewTrack(inst.NewPluck(48000, inst.DefaultPluck()), seq.Compile([]seq.Clip{{Len: seq.PPQ * 8, Pattern: pat}}))
	eng := engine.New(48000, &engine.Song{Timing: seq.Timing{BPM: 120, SampleRate: 48000}, Tracks: []*engine.Track{tr}, Master: 1})
	eng.Send(func(e *engine.Engine) { e.Play() })
	out, err := OpenOutput(eng, Config{Null: true})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	time.Sleep(300 * time.Millisecond)
	pos := eng.Position()
	if pos < 48000/10 {
		t.Fatalf("playhead only reached frame %d after 300 ms", pos)
	}
	if tr.TakePeak() == 0 {
		t.Fatal("track produced no audio through the device callback")
	}
}
