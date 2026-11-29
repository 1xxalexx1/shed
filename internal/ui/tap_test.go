package ui

import (
	"testing"
	"time"
)

func TestTapTempo(t *testing.T) {
	m := testModel(t, 120, 36)
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		m = press(m, "T")
		now = now.Add(500 * time.Millisecond) // 120 BPM
	}
	if m.proj.BPM != 120 || m.timing.BPM != 120 {
		t.Fatalf("bpm %v (%s)", m.proj.BPM, m.status)
	}
	now = now.Add(3 * time.Second) // a pause starts over
	for i := 0; i < 3; i++ {
		m = press(m, "T")
		now = now.Add(600 * time.Millisecond) // 100 BPM
	}
	if m.proj.BPM != 100 {
		t.Fatalf("bpm %v after restart", m.proj.BPM)
	}
	m = press(m, "e", "T") // works from the editor too
	if len(m.taps) != 4 {
		t.Fatalf("taps %d in the editor", len(m.taps))
	}
}
