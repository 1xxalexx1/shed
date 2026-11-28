package seq

import (
	"fmt"
	"testing"
)

func TestCompileLoopsAndCuts(t *testing.T) {
	p := &Pattern{Len: PPQ * 4, Notes: []Note{
		{Tick: 0, Len: PPQ, Pitch: 60, Vel: 100},
		{Tick: PPQ * 3, Len: PPQ * 2, Pitch: 64, Vel: 90}, // crosses loop end
	}}
	ev := Compile([]Clip{{Start: PPQ * 4, Len: PPQ * 6, Pattern: p}})
	// loop 1: 60 on/off, 64 on/off(cut at 4 beats); loop 2 (2 beats): 60 on/off
	want := []Event{
		{PPQ * 4, NoteOn, 60, 100},
		{PPQ * 5, NoteOff, 60, 0},
		{PPQ * 7, NoteOn, 64, 90},
		{PPQ * 8, NoteOff, 64, 0},
		{PPQ * 8, NoteOn, 60, 100},
		{PPQ * 9, NoteOff, 60, 0},
	}
	if len(ev) != len(want) {
		t.Fatalf("got %d events: %+v", len(ev), ev)
	}
	for i := range want {
		if ev[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, ev[i], want[i])
		}
	}
}

func TestOffBeforeOnAtSameTick(t *testing.T) {
	p := &Pattern{Len: PPQ * 2, Notes: []Note{
		{Tick: 0, Len: PPQ, Pitch: 60, Vel: 100},
		{Tick: PPQ, Len: PPQ, Pitch: 60, Vel: 100},
	}}
	ev := Compile([]Clip{{Len: PPQ * 2, Pattern: p}})
	if ev[1].Kind != NoteOff || ev[2].Kind != NoteOn || ev[1].Tick != ev[2].Tick {
		t.Fatalf("retrigger order wrong: %+v", ev)
	}
}

func TestTiming(t *testing.T) {
	tm := Timing{BPM: 120, SampleRate: 48000}
	// 120 BPM: one beat = 0.5 s = 24000 frames
	if f := tm.TickToFrame(PPQ); f != 24000 {
		t.Fatalf("beat frame = %d", f)
	}
	if tk := tm.FrameToTick(24000); tk != PPQ {
		t.Fatalf("frame tick = %d", tk)
	}
	if f := tm.TickToFrame(1); f != 25 {
		t.Fatalf("tick 1 frame = %d", f)
	}
}

func TestTickToPos(t *testing.T) {
	if s := TickToPos(PPQ*5+480, 4).String(); s != "002.2.480" {
		t.Fatalf("pos = %s", s)
	}
}

func TestSwing(t *testing.T) {
	p := &Pattern{Len: PPQ, Swing: 1, Notes: []Note{
		{Tick: 0, Len: 60, Pitch: 36, Vel: 100},
		{Tick: Sixteenth, Len: 60, Pitch: 42, Vel: 100},     // off-beat: late
		{Tick: 2 * Sixteenth, Len: 60, Pitch: 42, Vel: 100}, // on-beat 8th: straight
		{Tick: Sixteenth + 7, Len: 60, Pitch: 42, Vel: 100}, // off-grid: untouched
	}}
	var ons []int64
	for _, e := range Compile([]Clip{{Len: PPQ, Pattern: p}}) {
		if e.Kind == NoteOn {
			ons = append(ons, e.Tick)
		}
	}
	want := []int64{0, Sixteenth + 7, Sixteenth + Sixteenth/2, 2 * Sixteenth}
	if len(ons) != len(want) {
		t.Fatalf("ons = %v", ons)
	}
	for i := range want {
		if ons[i] != want[i] {
			t.Fatalf("ons = %v, want %v", ons, want)
		}
	}
}

func TestClipOffset(t *testing.T) {
	p := &Pattern{Len: PPQ * 4, Notes: []Note{
		{Tick: 0, Len: PPQ, Pitch: 60, Vel: 100},
		{Tick: PPQ * 2, Len: PPQ, Pitch: 62, Vel: 100},
	}}
	// Start 1 beat into the pattern; clip is 4 beats long, so it wraps.
	ev := Compile([]Clip{{Start: 0, Len: PPQ * 4, Offset: PPQ, Pattern: p}})
	var got []string
	for _, e := range ev {
		if e.Kind == NoteOn {
			got = append(got, fmt.Sprintf("%d@%d", e.Pitch, e.Tick))
		}
	}
	// 62 at pattern beat 2 -> clip beat 1; 60 at pattern beat 0 -> clip beat 3
	if fmt.Sprint(got) != "[62@960 60@2880]" {
		t.Fatalf("ons = %v", got)
	}
}
