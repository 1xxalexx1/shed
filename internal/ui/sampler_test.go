package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/wav"
)

func toneFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hit.wav")
	f, _ := os.Create(p)
	e, _ := wav.NewEncoder(f, 48000, wav.PCM16)
	l := make([]float32, 9600)
	for i := range l {
		l[i] = float32(0.6 * math.Sin(float64(i)*0.06))
	}
	e.Write(l, l)
	e.Close()
	f.Close()
	return p
}

func TestSamplerTrackFlow(t *testing.T) {
	m := testModel(t, 140, 40)
	m, _ = typeCmd(m, "track add sampler Vox")
	m, _ = typeCmd(m, "sample "+toneFile(t))
	drain(m)
	ti := len(m.proj.Tracks) - 1
	if m.proj.Tracks[ti].Sampler.File != "samples/hit.wav" {
		t.Fatalf("file %q (%s)", m.proj.Tracks[ti].Sampler.File, m.status)
	}
	sp, ok := m.song.Tracks[ti].Inst.(*inst.Sampler)
	if !ok || sp.S == nil {
		t.Fatal("live sampler has no sample")
	}
	// Audition through musical typing.
	m = press(m, "K", "a")
	drain(m)
	drain(m)
	if m.song.Tracks[ti].TakePeak() == 0 {
		t.Fatal("sampler audition silent")
	}
	m = press(m, "esc")
	m = ctrl(m, tea.KeyCtrlZ) // undo the sample load
	drain(m)
	if m.proj.Tracks[ti].Sampler.File != "" || sp.S != nil {
		t.Fatal("undo did not unload the sample")
	}
	// Save-as from an unsaved song keeps the sample.
	m = ctrl(m, tea.KeyCtrlY)
	target := filepath.Join(t.TempDir(), "song")
	m, _ = typeCmd(m, "w "+target)
	if _, err := os.Stat(filepath.Join(target+".shed", "samples", "hit.wav")); err != nil {
		t.Fatalf("sample not copied on save-as: %v (%s)", err, m.status)
	}
	m.sel = 0
	m, _ = typeCmd(m, "sample "+toneFile(t))
	if m.proj.Tracks[0].Sampler != nil {
		t.Fatal("loaded a sample into a drum track")
	}
}
