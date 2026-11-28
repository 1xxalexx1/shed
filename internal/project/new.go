package project

import (
	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

const bar = seq.PPQ * 4

// NewStarter returns a small three-track song so a fresh project makes sound
// straight away: drums, a bass line, and chords over Am-F-C-G.
func NewStarter(name string) *Project {
	bass := &seq.Pattern{Name: "bass1", Len: 4 * bar}
	roots := []int{45, 41, 48, 43} // A2 F2 C3 G2
	for b, root := range roots {
		for i, step := range []int64{0, 3, 6, 8, 11, 14} { // eighth-note-ish pulse on a 16th grid
			vel := 100
			if i == 0 {
				vel = 118
			}
			bass.Notes = append(bass.Notes, seq.Note{
				Tick: int64(b)*bar + step*seq.PPQ/4, Len: seq.PPQ / 4 * 2, Pitch: root, Vel: vel,
			})
		}
	}
	chords := &seq.Pattern{Name: "chords1", Len: 4 * bar}
	voicings := [][]int{{57, 60, 64}, {57, 60, 65}, {55, 60, 64}, {55, 59, 62}} // Am F C G
	for b, v := range voicings {
		for _, n := range v {
			chords.Notes = append(chords.Notes, seq.Note{Tick: int64(b) * bar, Len: bar - seq.PPQ/4, Pitch: n, Vel: 80})
		}
	}
	beat := &seq.Pattern{Name: "beat1", Len: bar, Swing: 0.25}
	hit := func(step int64, note, vel int) {
		beat.Notes = append(beat.Notes, seq.Note{Tick: step * seq.Sixteenth, Len: seq.Sixteenth, Pitch: note, Vel: vel})
	}
	kick, snare, hat, ohat := inst.PieceInfo[inst.Kick].Note, inst.PieceInfo[inst.Snare].Note, inst.PieceInfo[inst.Hat].Note, inst.PieceInfo[inst.OpenHat].Note
	for _, st := range []int64{0, 8, 10} {
		hit(st, kick, 120)
	}
	hit(4, snare, 110)
	hit(12, snare, 115)
	for st := int64(0); st < 14; st += 2 {
		v := 70
		if st%4 == 0 {
			v = 95
		}
		hit(st, hat, v)
	}
	hit(14, ohat, 85)

	keysP := inst.DefaultPluck()
	keysP.Osc1, keysP.Osc2, keysP.Detune, keysP.Mix = dsp.Triangle, dsp.Saw, 9, 0.3
	keysP.Cutoff, keysP.EnvAmt, keysP.Attack, keysP.Decay, keysP.Sustain, keysP.Release = 900, 2, 0.01, 1.2, 0.35, 0.4
	keysP.Gain = 0.3
	return &Project{
		FormatVersion: FormatVersion,
		Name:          name,
		BPM:           100,
		TimeSig:       [2]int{4, 4},
		Key:           "A min",
		MasterDB:      -1,
		Loop:          Loop{Enabled: true, Start: 0, End: 4 * bar},
		Tracks: []Track{
			{Name: "Drums", Type: "drums", Inst: "kit", Kit: KitToDisk(inst.DefaultKit()),
				Clips: []Clip{{Start: 0, Length: 8 * bar, Pattern: "beat1"}}},
			{Name: "Bass", Type: "synth", Inst: "pluck", Pluck: PluckToDisk(inst.DefaultPluck()),
				Clips: []Clip{{Start: 0, Length: 8 * bar, Pattern: "bass1"}}},
			{Name: "Keys", Type: "synth", Inst: "pluck", VolumeDB: -2, Pan: 0.2, Pluck: PluckToDisk(keysP),
				Clips: []Clip{{Start: 0, Length: 8 * bar, Pattern: "chords1"}}},
		},
		Patterns: map[string]*seq.Pattern{"beat1": beat, "bass1": bass, "chords1": chords},
	}
}
