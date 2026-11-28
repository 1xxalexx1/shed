package device

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/1xxalexx1/shed/internal/wav"
)

func TestRecordingNullBackend(t *testing.T) {
	p := filepath.Join(t.TempDir(), "take.wav")
	r, err := StartRecording(p, Config{SampleRate: 48000, Null: true})
	if err != nil {
		t.Skip("no null capture device:", err)
	}
	time.Sleep(300 * time.Millisecond)
	frames, dropped, err := r.Stop()
	if err != nil {
		t.Fatal(err)
	}
	if frames < 48000/10 || dropped != 0 {
		t.Fatalf("frames %d dropped %d", frames, dropped)
	}
	a, err := wav.ReadFile(p)
	if err != nil || int64(a.Frames()) != frames || a.Rate != 48000 {
		t.Fatalf("file: %v frames %d rate %d", err, a.Frames(), a.Rate)
	}
}
