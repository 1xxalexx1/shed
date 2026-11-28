package ui

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/wav"
)

// startTake opens the input for an audio take that will sit at tick at.
func (m *Model) startTake(at int64) bool {
	if m.recorder == nil {
		m.status = "Audio recording isn't available: no input device."
		return false
	}
	if err := os.MkdirAll(filepath.Join(m.dir, "samples"), 0o755); err != nil {
		m.status = "Couldn't make the samples folder: " + err.Error()
		return false
	}
	rel := ""
	for i := 1; ; i++ {
		rel = fmt.Sprintf("samples/take-%d.wav", i)
		if _, err := os.Stat(filepath.Join(m.dir, rel)); os.IsNotExist(err) {
			break
		}
	}
	r, err := m.recorder(filepath.Join(m.dir, rel), int(m.timing.SampleRate))
	if err != nil {
		m.status = "Couldn't record: " + err.Error()
		return false
	}
	m.rec.audio, m.rec.take, m.rec.takeStart, m.rec.takeSkip = r, rel, at, 0
	if !m.playing {
		// The file starts with the count-in: skip it.
		m.rec.takeSkip = int64(m.rec.countBars) * int64(m.proj.TimeSig[0]) * seq.PPQ
	}
	return true
}

// finishTake stops the capture and places the take. It returns a status
// message.
func (m *Model) finishTake() string {
	r, rel := m.rec.audio, m.rec.take
	m.rec.audio, m.rec.level = nil, 0
	frames, dropped, err := r.Stop()
	path := filepath.Join(m.dir, rel)
	if err != nil {
		return "Recording failed: " + err.Error()
	}
	a, err := wav.ReadFile(path)
	if err != nil {
		return "Couldn't read the take back: " + err.Error()
	}
	if m.proj.Samples == nil {
		m.proj.Samples = map[string]*inst.Sample{}
	}
	if m.proj.Dir == "" {
		m.proj.Dir = m.dir
	}
	m.proj.Samples[rel] = &inst.Sample{L: a.L, R: a.R, Rate: float64(a.Rate)}
	start, skip := m.rec.takeStart, m.rec.takeSkip
	n := m.proj.SampleTicks(rel) - skip
	if lp := m.proj.Loop; lp.Enabled && start >= lp.Start && start < lp.End {
		n = min(n, lp.End-start) // keep the first pass through the loop
	}
	if frames == 0 || n <= 0 {
		os.Remove(path)
		delete(m.proj.Samples, rel)
		return "Stopped before the count-in finished: nothing recorded."
	}
	ti := m.rec.track
	m.carve(ti, start, start+n)
	t := &m.proj.Tracks[ti]
	t.Clips = append(t.Clips, project.Clip{Start: start, Length: n, Offset: skip, Audio: rel})
	m.rec.took++
	m.dirty = true
	msg := fmt.Sprintf("Recorded %.1f s into %s (%s). ctrl+z undoes the take.",
		float64(n)*60/(m.proj.BPM*seq.PPQ), t.Name, rel)
	if dropped > 0 {
		msg += fmt.Sprintf(" Warning: %d frames lost, the disk was too slow.", dropped)
	}
	return msg
}

// carve clears [a, b) on track ti: clips inside are removed, clips across
// an edge are trimmed (a clip spanning the range is split around it).
func (m *Model) carve(ti int, a, b int64) {
	t := &m.proj.Tracks[ti]
	var out []project.Clip
	for _, c := range t.Clips {
		end := c.Start + c.Length
		if end <= a || c.Start >= b {
			out = append(out, c)
			continue
		}
		if c.Start < a {
			left := c
			left.Length = a - c.Start
			out = append(out, left)
		}
		if end > b {
			right := c
			right.Start, right.Length, right.Offset = b, end-b, c.Offset+b-c.Start
			out = append(out, right)
		}
	}
	t.Clips = out
}
