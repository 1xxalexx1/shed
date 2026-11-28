// Package seq turns patterns and clips into flat, time-sorted note events and
// maps musical time (ticks) to sample frames.
package seq

import (
	"fmt"
	"sort"
)

// PPQ is ticks per quarter note.
const PPQ = 960

// Note is one MIDI note inside a pattern. Tick and Len are in ticks relative
// to the pattern start.
type Note struct {
	Tick  int64
	Len   int64
	Pitch int // MIDI 0..127
	Vel   int // 1..127
}

// Pattern is a reusable MIDI clip body.
type Pattern struct {
	Name  string
	Len   int64   // loop length in ticks
	Swing float64 // 0 = straight, 1 = off-beat 16ths late by half a 16th
	Notes []Note
}

// Sixteenth is one 16th note in ticks.
const Sixteenth = PPQ / 4

// swingShift returns how late a note at pattern tick t plays.
func (p *Pattern) swingShift(t int64) int64 {
	if p.Swing <= 0 || t%Sixteenth != 0 || (t/Sixteenth)%2 == 0 {
		return 0
	}
	sw := p.Swing
	if sw > 1 {
		sw = 1
	}
	return int64(sw * Sixteenth / 2)
}

// Clip places a pattern on a track's timeline. If Len exceeds the pattern
// length, the pattern loops within the clip. Offset starts playback that many
// ticks into the pattern (used when a clip is split).
type Clip struct {
	Start   int64
	Len     int64
	Offset  int64
	Pattern *Pattern
}

// Kind is an event type.
type Kind uint8

const (
	NoteOff Kind = iota // sorts first at equal ticks so retriggers work
	NoteOn
)

// Event is a note event at an absolute tick.
type Event struct {
	Tick  int64
	Kind  Kind
	Pitch uint8
	Vel   uint8
}

// Compile flattens clips into a time-sorted event list. Notes are cut at the
// clip end and at each pattern-loop boundary.
func Compile(clips []Clip) []Event {
	var ev []Event
	for _, c := range clips {
		p := c.Pattern
		if p == nil || p.Len <= 0 || c.Len <= 0 {
			continue
		}
		off0 := ((c.Offset % p.Len) + p.Len) % p.Len
		// rs is where each pattern repetition starts, relative to the clip.
		for rs := -off0; rs < c.Len; rs += p.Len {
			loopStart, loopEnd := max(rs, 0), min(rs+p.Len, c.Len)
			for _, n := range p.Notes {
				if n.Tick < 0 || n.Tick >= p.Len || n.Len <= 0 {
					continue
				}
				on := rs + n.Tick + p.swingShift(n.Tick)
				if rs+n.Tick < loopStart || on >= loopEnd {
					continue
				}
				end := min(on+n.Len, loopEnd)
				ev = append(ev,
					Event{Tick: c.Start + on, Kind: NoteOn, Pitch: clampByte(n.Pitch, 0), Vel: clampByte(n.Vel, 1)},
					Event{Tick: c.Start + end, Kind: NoteOff, Pitch: clampByte(n.Pitch, 0)})
			}
		}
	}
	sort.SliceStable(ev, func(i, j int) bool {
		if ev[i].Tick != ev[j].Tick {
			return ev[i].Tick < ev[j].Tick
		}
		return ev[i].Kind < ev[j].Kind
	})
	return ev
}

func clampByte(v, lo int) uint8 {
	if v < lo {
		v = lo
	}
	if v > 127 {
		v = 127
	}
	return uint8(v)
}

// Timing maps ticks to frames at a constant tempo.
type Timing struct {
	BPM        float64
	SampleRate float64
}

// FramesPerTick is the (fractional) number of frames in one tick.
func (t Timing) FramesPerTick() float64 {
	return t.SampleRate * 60 / (t.BPM * PPQ)
}

// TickToFrame returns the first frame at or after tick.
func (t Timing) TickToFrame(tick int64) int64 {
	// Exact rational arithmetic when BPM and rate are integral, which they
	// almost always are; keeps offline render deterministic.
	num := float64(tick) * t.SampleRate * 60
	den := t.BPM * PPQ
	f := num / den
	fi := int64(f)
	if float64(fi) < f {
		fi++
	}
	return fi
}

// FrameToTick returns the tick containing frame.
func (t Timing) FrameToTick(frame int64) int64 {
	return int64(float64(frame) * t.BPM * PPQ / (t.SampleRate * 60))
}

// Pos is a musical position for display.
type Pos struct{ Bar, Beat, Tick int64 }

// TickToPos converts an absolute tick to bar.beat.tick (1-based bar and beat)
// for a time signature with beatsPerBar quarter-note beats.
func TickToPos(tick int64, beatsPerBar int) Pos {
	if beatsPerBar <= 0 {
		beatsPerBar = 4
	}
	beat := tick / PPQ
	return Pos{Bar: beat/int64(beatsPerBar) + 1, Beat: beat%int64(beatsPerBar) + 1, Tick: tick % PPQ}
}

func (p Pos) String() string { return fmt.Sprintf("%03d.%d.%03d", p.Bar, p.Beat, p.Tick) }

// SearchTick returns the index of the first event with Tick >= tick.
func SearchTick(ev []Event, tick int64) int {
	return sort.Search(len(ev), func(i int) bool { return ev[i].Tick >= tick })
}
