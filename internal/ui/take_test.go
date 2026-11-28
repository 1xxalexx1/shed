package ui

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/wav"
)

// fakeRec writes `frames` frames of a tone when stopped.
type fakeRec struct {
	path   string
	frames *int
}

func (f *fakeRec) Level() float32 { return 0.5 }
func (f *fakeRec) Stop() (int64, int64, error) {
	fh, err := os.Create(f.path)
	if err != nil {
		return 0, 0, err
	}
	e, _ := wav.NewEncoder(fh, 48000, wav.PCM24)
	l := make([]float32, *f.frames)
	for i := range l {
		l[i] = float32(0.5 * math.Sin(float64(i)*0.05))
	}
	e.Write(l, l)
	e.Close()
	fh.Close()
	return int64(*f.frames), 0, nil
}

func audioModel(t *testing.T, frames *int) Model {
	m := testModel(t, 140, 40).WithRecorder(func(path string, rate int) (Recorder, error) {
		if rate != 48000 {
			t.Fatalf("rate %d", rate)
		}
		return &fakeRec{path, frames}, nil
	})
	m, _ = typeCmd(m, "track add audio Vox")
	m = press(m, "o") // no loop
	return m
}

func TestAudioTakeAfterCountIn(t *testing.T) {
	frames := 0
	m := audioModel(t, &frames)
	ti := len(m.proj.Tracks) - 1
	undo := len(m.hist.undo)
	m = press(m, "R")
	m = advance(m, 1024)
	if !strings.Contains(m.View(), "in ") {
		t.Fatal("no input meter")
	}
	bar := int(m.timing.TickToFrame(m.bar()))
	m = advance(m, bar*3) // 1 bar count-in + 2 bars recorded
	frames = bar * 3
	m = press(m, "R")
	cl := m.proj.Tracks[ti].Clips
	if len(cl) != 1 {
		t.Fatalf("clips %+v (%s)", cl, m.status)
	}
	c := cl[0]
	if c.Start != 0 || c.Offset != m.bar() || c.Audio != "samples/take-1.wav" {
		t.Fatalf("clip %+v", c)
	}
	if d := c.Length - 2*m.bar(); d < 0 || d > 2 {
		t.Fatalf("length %d want %d", c.Length, 2*m.bar())
	}
	if !strings.Contains(m.status, "Recorded") || len(m.hist.undo) != undo+1 {
		t.Fatalf("status %q undo %d", m.status, len(m.hist.undo)-undo)
	}
	drain(m)
	if len(m.song.Tracks[ti].Audio) != 1 {
		t.Fatal("take not in the engine")
	}
	// A second take punched in at bar 2 trims the first.
	m = press(m, " ") // R stopped recording only; the transport is still running
	m = advance(m, 512)
	m.acur = m.bar()
	m = press(m, "g", " ")
	m = advance(m, 512)
	m = press(m, "R")
	m = advance(m, bar/2)
	frames = bar / 2
	m = press(m, "R")
	cl = m.proj.Tracks[ti].Clips
	if len(cl) != 3 || cl[0].Length != cl[2].Start || cl[2].Audio != "samples/take-2.wav" {
		t.Fatalf("after punch-in %+v (%s) playing %v", cl, m.status, m.playing)
	}
	if cl[1].Offset != cl[0].Offset+(cl[1].Start-cl[0].Start) {
		t.Fatalf("right part offset %+v", cl[1])
	}
	m = press(m, " ")
	m = ctrl(m, tea.KeyCtrlZ)
	if len(m.proj.Tracks[ti].Clips) != 1 {
		t.Fatal("undo did not remove the second take")
	}
	// Save keeps the takes.
	m, _ = typeCmd(m, "w "+filepath.Join(t.TempDir(), "song"))
	if m.dirty {
		t.Fatalf("save failed: %s", m.status)
	}
}

func TestAudioTakeCancelledInCountIn(t *testing.T) {
	frames := 0
	m := audioModel(t, &frames)
	undo := len(m.hist.undo)
	m = press(m, "R")
	m = advance(m, 2048)
	frames = 2048
	m = press(m, " ")
	if len(m.proj.Tracks[len(m.proj.Tracks)-1].Clips) != 0 || len(m.hist.undo) != undo {
		t.Fatalf("cancelled take left a clip or undo step: %s", m.status)
	}
	if _, err := os.Stat(filepath.Join(m.dir, "samples", "take-1.wav")); !os.IsNotExist(err) {
		t.Fatal("cancelled take left its file")
	}
}

func TestAudioRecordWithoutDevice(t *testing.T) {
	m := testModel(t, 140, 40).WithRecorder(func(string, int) (Recorder, error) {
		return nil, errors.New("no mic")
	})
	m, _ = typeCmd(m, "track add audio Vox")
	m = press(m, "R")
	if m.rec.on || !strings.Contains(m.status, "no mic") {
		t.Fatalf("rec %v status %q", m.rec.on, m.status)
	}
	m = testModel(t, 140, 40)
	m, _ = typeCmd(m, "track add audio Vox")
	m = press(m, "R")
	if m.rec.on || !strings.Contains(m.status, "no input device") {
		t.Fatalf("nil recorder: %q", m.status)
	}
}

func TestQuitWhileRecordingKeepsTake(t *testing.T) {
	frames := 0
	m := audioModel(t, &frames)
	m, _ = typeCmd(m, "countin 0")
	m, _ = typeCmd(m, "w "+filepath.Join(t.TempDir(), "q"))
	m = press(m, "R")
	m = advance(m, 48000)
	frames = 48000
	m = press(m, "q")
	ti := len(m.proj.Tracks) - 1
	if m.rec.on || len(m.proj.Tracks[ti].Clips) != 1 || !m.quitArmed {
		t.Fatalf("q while recording: rec %v clips %d (%s)", m.rec.on, len(m.proj.Tracks[ti].Clips), m.status)
	}
	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = nm.(Model)
	if m.dirty {
		t.Fatalf("not saved: %s", m.status)
	}
}
