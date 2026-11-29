package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/seq"
)

func (m *Model) setBPM(bpm float64) {
	m.proj.BPM = bpm
	m.timing = seq.Timing{BPM: bpm, SampleRate: m.timing.SampleRate}
	t := m.timing
	m.send(func(e *engine.Engine) { e.SetTiming(t) })
	m.dirty = true
}

// tap is tap tempo (T): the BPM follows the average of the last few taps.
// A pause of two seconds starts over.
func (m *Model) tap() {
	now := time.Now()
	if m.clock != nil {
		now = m.clock()
	}
	if n := len(m.taps); n > 0 && now.Sub(m.taps[n-1]) > 2*time.Second {
		m.taps = m.taps[:0]
	}
	m.taps = append(m.taps, now)
	if len(m.taps) > 8 {
		m.taps = m.taps[len(m.taps)-8:]
	}
	if len(m.taps) < 2 {
		m.status = "Tap tempo: keep pressing T on the beat."
		return
	}
	avg := m.taps[len(m.taps)-1].Sub(m.taps[0]).Seconds() / float64(len(m.taps)-1)
	bpm := math.Round(60 / avg)
	if bpm < 20 || bpm > 400 {
		m.status = "Tap tempo: that's outside 20-400 BPM."
		return
	}
	m.mergeUndo = len(m.taps) > 2 // one undo step for the whole run of taps
	m.setBPM(bpm)
	m.status = fmt.Sprintf("Tap tempo: %g BPM (%d taps). ctrl+z undoes it.", bpm, len(m.taps))
}
