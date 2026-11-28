package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

const sr = 48000

// probe records note events with the frame offset they landed on.
type probe struct {
	frame int64
	hits  []string
}

func (p *probe) NoteOn(pitch, vel int) {
	p.hits = append(p.hits, fmt.Sprintf("on %d @%d", pitch, p.frame))
}
func (p *probe) NoteOff(pitch int) {
	p.hits = append(p.hits, fmt.Sprintf("off %d @%d", pitch, p.frame))
}
func (p *probe) AllOff()               {}
func (p *probe) Render(l, r []float32) { p.frame += int64(len(l)) }

func song(in inst.Instrument, notes ...seq.Note) *Song {
	pat := &seq.Pattern{Len: seq.PPQ * 4, Notes: notes}
	ev := seq.Compile([]seq.Clip{{Len: seq.PPQ * 4, Pattern: pat}})
	return &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{NewTrack(in, ev)}, Master: 1}
}

func TestSampleAccurateEvents(t *testing.T) {
	p := &probe{}
	// tick 1 -> frame 25 at 120 BPM / 48k; lands mid-block
	e := New(sr, song(p, seq.Note{Tick: 1, Len: seq.PPQ, Pitch: 60, Vel: 100}))
	e.Play()
	l, r := make([]float32, 256), make([]float32, 256)
	for i := 0; i < 200; i++ {
		e.Process(l, r)
	}
	want := []string{"on 60 @25", "off 60 @24025"}
	if fmt.Sprint(p.hits) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", p.hits, want)
	}
}

func TestLoopWraps(t *testing.T) {
	p := &probe{}
	s := song(p, seq.Note{Tick: 0, Len: seq.PPQ / 2, Pitch: 60, Vel: 100})
	s.Loop, s.LoopStart, s.LoopEnd = true, 0, seq.PPQ
	e := New(sr, s)
	e.Play()
	l, r := make([]float32, 1000), make([]float32, 1000)
	for i := 0; i < 72; i++ { // 72000 frames = 3 loops of 24000
		e.Process(l, r)
	}
	ons := 0
	for _, h := range p.hits {
		if h[:2] == "on" {
			ons++
		}
	}
	if ons != 3 {
		t.Fatalf("loop fired %d note-ons: %v", ons, p.hits)
	}
	if pos := e.Position(); pos != 0 && pos >= 24000 {
		t.Fatalf("playhead escaped loop: %d", pos)
	}
}

func TestMuteSoloPan(t *testing.T) {
	mk := func() *Track {
		return NewTrack(inst.NewPluck(sr, inst.DefaultPluck()), seq.Compile([]seq.Clip{{Len: seq.PPQ, Pattern: &seq.Pattern{Len: seq.PPQ, Notes: []seq.Note{{Len: seq.PPQ, Pitch: 60, Vel: 100}}}}}))
	}
	a, b := mk(), mk()
	a.Pan = -1
	b.Solo = true
	e := New(sr, &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{a, b}, Master: 1})
	e.Play()
	l, r := make([]float32, 4800), make([]float32, 4800)
	e.Process(l, r)
	if a.TakePeak() != 0 {
		t.Fatal("non-solo track sounded")
	}
	if b.TakePeak() == 0 {
		t.Fatal("solo track silent")
	}
	b.Solo, b.Mute = false, true
	e.Locate(0)
	e.Process(l, r)
	var rp float64
	for _, v := range r {
		rp = math.Max(rp, math.Abs(float64(v)))
	}
	if rp > 1e-6 {
		t.Fatalf("hard-left track leaked right: %v", rp)
	}
}

func renderHash(t *testing.T, block int) string {
	t.Helper()
	s := song(inst.NewPluck(sr, inst.DefaultPluck()),
		seq.Note{Tick: 0, Len: 480, Pitch: 48, Vel: 110},
		seq.Note{Tick: 960, Len: 480, Pitch: 55, Vel: 90},
		seq.Note{Tick: 1920, Len: 960, Pitch: 60, Vel: 100},
		seq.Note{Tick: 1920, Len: 960, Pitch: 64, Vel: 100})
	h := sha256.New()
	var b [4]byte
	err := RenderOffline(sr, s, RenderOptions{End: seq.PPQ * 4, MaxTail: 2, Block: block}, func(l, r []float32) error {
		for i := range l {
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(l[i]))
			h.Write(b[:])
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(r[i]))
			h.Write(b[:])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestOfflineRenderDeterministic(t *testing.T) {
	a, b := renderHash(t, 256), renderHash(t, 256)
	if a != b {
		t.Fatal("same render produced different output")
	}
}

func TestBlockSizeIndependent(t *testing.T) {
	// Sample-accurate events mean output must not depend on block size.
	if a, b := renderHash(t, 256), renderHash(t, 97); a != b {
		t.Fatal("output depends on block size")
	}
}

func TestProcessNoAllocs(t *testing.T) {
	s := song(inst.NewPluck(sr, inst.DefaultPluck()), seq.Note{Len: seq.PPQ, Pitch: 60, Vel: 100})
	s.Loop, s.LoopEnd = true, seq.PPQ*2
	e := New(sr, s)
	e.Play()
	l, r := make([]float32, 256), make([]float32, 256)
	if n := testing.AllocsPerRun(500, func() { e.Process(l, r) }); n != 0 {
		t.Fatalf("%v allocs per Process", n)
	}
}

func TestQueue(t *testing.T) {
	e := New(sr, nil)
	ran := 0
	for i := 0; i < 256; i++ {
		if !e.Send(func(*Engine) { ran++ }) {
			t.Fatalf("queue full at %d", i)
		}
	}
	if e.Send(func(*Engine) {}) {
		t.Fatal("queue accepted past capacity")
	}
	e.Process(nil, nil)
	if ran != 256 {
		t.Fatalf("ran %d commands", ran)
	}
}

func TestSetEventsReindexes(t *testing.T) {
	p := &probe{}
	s := song(p, seq.Note{Tick: 0, Len: seq.PPQ / 2, Pitch: 60, Vel: 100})
	e := New(sr, s)
	e.Play()
	l, r := make([]float32, 1200), make([]float32, 1200)
	for i := 0; i < 20; i++ { // to frame 24000 = tick 960
		e.Process(l, r)
	}
	pat := &seq.Pattern{Len: seq.PPQ * 4, Notes: []seq.Note{
		{Tick: 0, Len: 10, Pitch: 40, Vel: 1},             // behind the playhead: skipped
		{Tick: seq.PPQ * 2, Len: 10, Pitch: 72, Vel: 100}, // ahead: plays
	}}
	e.SetEvents(s.Tracks[0], seq.Compile([]seq.Clip{{Len: seq.PPQ * 4, Pattern: pat}}))
	for i := 0; i < 40; i++ {
		e.Process(l, r)
	}
	got := fmt.Sprint(p.hits)
	if got != "[on 60 @0 off 60 @12000 on 72 @48000 off 72 @48250]" {
		t.Fatalf("hits = %s", got)
	}
}

func TestInsertsRunAndStayAllocFree(t *testing.T) {
	s := song(inst.NewPluck(sr, inst.DefaultPluck()), seq.Note{Len: seq.PPQ, Pitch: 60, Vel: 100})
	rev, _ := fx.Lookup("reverb")
	dl, _ := fx.Lookup("delay")
	s.Tracks[0].Inserts = []fx.Effect{dl.Build(sr, 120, nil)}
	s.MasterInserts = []fx.Effect{rev.Build(sr, 120, nil)}
	s.Loop, s.LoopEnd = true, seq.PPQ*2
	e := New(sr, s)
	e.Play()
	l, r := make([]float32, 256), make([]float32, 256)
	if n := testing.AllocsPerRun(300, func() { e.Process(l, r) }); n != 0 {
		t.Fatalf("%v allocs with inserts", n)
	}
	// After the note ends and the loop is off, the delay/reverb tail rings on.
	e.Stop()
	e.Process(l, r)
	var pk float64
	for i := 0; i < 20; i++ {
		e.Process(l, r)
		for _, v := range l {
			pk = math.Max(pk, math.Abs(float64(v)))
		}
	}
	if pk == 0 {
		t.Fatal("no effect tail after stop")
	}
}

type tempoProbe struct {
	probe
	bpm float64
}

func (p *tempoProbe) SetTempo(bpm float64) { p.bpm = bpm }

func TestSetTimingReachesInstruments(t *testing.T) {
	tp := &tempoProbe{}
	song := &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{NewTrack(tp, nil)}, Master: 1}
	e := New(sr, song)
	e.SetTiming(seq.Timing{BPM: 87, SampleRate: sr})
	if tp.bpm != 87 {
		t.Fatalf("instrument tempo %v", tp.bpm)
	}
}

type offProbe struct{ probe }

func (p *offProbe) AllOff() { p.hits = append(p.hits, "alloff") }

func TestMergeEventsKeepsNotesAndSkips(t *testing.T) {
	p := &offProbe{}
	tr := NewTrack(p, nil)
	song := &Song{Timing: seq.Timing{BPM: 120, SampleRate: sr}, Tracks: []*Track{tr}, Master: 1}
	e := New(sr, song)
	e.Play()
	l, r := make([]float32, 480), make([]float32, 480)
	e.Process(l, r) // pos = 480 frames = 20 ticks at 120 BPM
	ev := []seq.Event{
		{Tick: 40, Kind: seq.NoteOn, Pitch: 60, Vel: 100},  // inside the skip window
		{Tick: 100, Kind: seq.NoteOff, Pitch: 60},          // still fires
		{Tick: 400, Kind: seq.NoteOn, Pitch: 62, Vel: 100}, // after it: plays
	}
	p.hits = nil
	e.MergeEvents(tr, ev, 240)
	for i := 0; i < 20; i++ {
		e.Process(l, r)
	}
	got := strings.Join(p.hits, ",")
	if strings.Contains(got, "on 60") || !strings.Contains(got, "off 60") || !strings.Contains(got, "on 62") || strings.Contains(got, "alloff") {
		t.Fatalf("hits %s", got)
	}
}
