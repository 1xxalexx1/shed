// Package project loads and saves .shed project directories.
package project

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

// FormatVersion is the on-disk format this build writes.
const FormatVersion = 1

// Project is one song on disk.
type Project struct {
	FormatVersion int      `toml:"format_version"`
	Name          string   `toml:"name"`
	BPM           float64  `toml:"bpm"`
	TimeSig       [2]int   `toml:"time_signature"`
	Key           string   `toml:"key"`
	MasterDB      float64  `toml:"master_db"`
	MasterEffects []Effect `toml:"master_effects,omitempty"`
	Loop          Loop     `toml:"loop"`
	Markers       []Marker `toml:"markers,omitempty"`
	Tracks        []Track  `toml:"tracks"`

	// Patterns are stored one per file under patterns/, keyed by name.
	Patterns map[string]*seq.Pattern `toml:"-"`
	// Samples caches decoded audio by project-relative path. Samples are
	// immutable, so clones share it.
	Samples map[string]*inst.Sample `toml:"-"`
	// Dir is where the project (and its samples) currently live; "" for a
	// song that was never saved.
	Dir string `toml:"-"`
	// Warnings are non-fatal problems found while loading.
	Warnings []string `toml:"-"`
}

// Loop is the loop region in ticks.
type Loop struct {
	Enabled bool  `toml:"enabled"`
	Start   int64 `toml:"start"`
	End     int64 `toml:"end"`
}

// Track is one lane.
type Track struct {
	Name     string   `toml:"name"`
	Type     string   `toml:"type"`             // synth or drums
	Inst     string   `toml:"instrument"`       // pluck
	Preset   string   `toml:"preset,omitempty"` // starting point; the instrument block overrides it
	VolumeDB float64  `toml:"volume_db"`
	Pan      float64  `toml:"pan"`
	Mute     bool     `toml:"mute"`
	Solo     bool     `toml:"solo"`
	Pluck    *Pluck   `toml:"pluck,omitempty"`
	Pad      *Pad     `toml:"pad,omitempty"`
	FM       *FM      `toml:"fm,omitempty"`
	Kit      *Kit     `toml:"kit,omitempty"`
	Sampler  *Sampler `toml:"sampler,omitempty"`
	Wave     *Wave    `toml:"wave,omitempty"`
	Effects  []Effect `toml:"effects,omitempty"`
	Clips    []Clip   `toml:"clips"`
	// Automation curves; see automation.go.
	Automation []Automation `toml:"automation,omitempty"`
}

// Clip places a pattern on the timeline (ticks).
type Clip struct {
	Start   int64  `toml:"start"`
	Length  int64  `toml:"length"`
	Offset  int64  `toml:"offset,omitempty"` // ticks into the pattern (or audio)
	Pattern string `toml:"pattern,omitempty"`
	Audio   string `toml:"audio,omitempty"` // audio tracks: WAV path relative to the project
}

// Pluck is the on-disk form of inst.PluckParams.
type Pluck struct {
	Osc1     string  `toml:"osc1"`
	Osc2     string  `toml:"osc2"`
	Detune   float64 `toml:"detune_cents"`
	Mix      float64 `toml:"mix"`
	Cutoff   float64 `toml:"cutoff_hz"`
	Res      float64 `toml:"resonance"`
	EnvAmt   float64 `toml:"filter_env_octaves"`
	FAttack  float64 `toml:"filter_attack"`
	FDecay   float64 `toml:"filter_decay"`
	FSustain float64 `toml:"filter_sustain"`
	FRelease float64 `toml:"filter_release"`
	Attack   float64 `toml:"attack"`
	Decay    float64 `toml:"decay"`
	Sustain  float64 `toml:"sustain"`
	Release  float64 `toml:"release"`
	GainDB   float64 `toml:"gain_db"`
}

// PluckToDisk converts runtime params to their file form.
func PluckToDisk(p inst.PluckParams) *Pluck {
	return &Pluck{
		Osc1: p.Osc1.String(), Osc2: p.Osc2.String(), Detune: p.Detune, Mix: p.Mix,
		Cutoff: p.Cutoff, Res: p.Res, EnvAmt: p.EnvAmt,
		FAttack: p.FAttack, FDecay: p.FDecay, FSustain: p.FSustain, FRelease: p.FRelease,
		Attack: p.Attack, Decay: p.Decay, Sustain: p.Sustain, Release: p.Release,
		GainDB: round(dsp.GainToDb(p.Gain), 2),
	}
}

// Params converts the file form to runtime params.
func (p *Pluck) Params() (inst.PluckParams, error) {
	o1, ok1 := dsp.ParseWave(p.Osc1)
	o2, ok2 := dsp.ParseWave(p.Osc2)
	if !ok1 || !ok2 {
		return inst.PluckParams{}, fmt.Errorf("unknown waveform %q/%q (use sine, saw, square, tri)", p.Osc1, p.Osc2)
	}
	return inst.PluckParams{
		Osc1: o1, Osc2: o2, Detune: p.Detune, Mix: p.Mix,
		Cutoff: p.Cutoff, Res: p.Res, EnvAmt: p.EnvAmt,
		FAttack: p.FAttack, FDecay: p.FDecay, FSustain: p.FSustain, FRelease: p.FRelease,
		Attack: p.Attack, Decay: p.Decay, Sustain: p.Sustain, Release: p.Release,
		Gain: dsp.DbToGain(p.GainDB),
	}, nil
}

func round(v float64, places int) float64 {
	k := math.Pow(10, float64(places))
	return math.Round(v*k) / k
}

var patternName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidPatternName reports whether s can be used as a pattern file name.
func ValidPatternName(s string) bool { return patternName.MatchString(s) }

// Length returns the song end in ticks: the end of the last clip.
func (p *Project) Length() int64 {
	var end int64
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			end = max(end, c.Start+c.Length)
		}
	}
	return end
}

// Validate checks references and ranges.
func (p *Project) Validate() error {
	if p.BPM < 20 || p.BPM > 400 {
		return fmt.Errorf("bpm %v out of range 20-400", p.BPM)
	}
	if p.TimeSig[0] < 1 || p.TimeSig[0] > 32 || p.TimeSig[1] != 4 {
		return fmt.Errorf("time signature %d/%d not supported (n/4 only for now)", p.TimeSig[0], p.TimeSig[1])
	}
	if err := p.validateMarkers(); err != nil {
		return err
	}
	if err := p.validateSamplePaths(); err != nil {
		return err
	}
	if err := validateEffects("master", p.MasterEffects); err != nil {
		return err
	}
	for i, t := range p.Tracks {
		if err := validateEffects(fmt.Sprintf("track %q", t.Name), t.Effects); err != nil {
			return err
		}
		switch {
		case t.Type == "synth" && t.Inst == "pluck" && t.Pluck != nil:
		case t.Type == "synth" && t.Inst == "pad" && t.Pad != nil:
		case t.Type == "synth" && t.Inst == "fm" && t.FM != nil:
		case t.Type == "synth" && t.Inst == "wave" && t.Wave != nil:
		case t.Type == "drums" && t.Inst == "kit" && t.Kit != nil:
		case t.Type == "sampler" && t.Inst == "sampler" && t.Sampler != nil:
		case t.Type == "audio" && t.Inst == "none":
		default:
			return fmt.Errorf("track %d %q: unsupported %s/%s track (this build has synth with pluck, pad, fm, or wave, drums with kit, sampler, and audio)", i+1, t.Name, t.Type, t.Inst)
		}
		if _, err := t.RuntimeParams(); err != nil {
			return fmt.Errorf("track %d %q: %w", i+1, t.Name, err)
		}
		if err := validateAutomation(t); err != nil {
			return err
		}
		for _, c := range t.Clips {
			switch {
			case t.Type == "audio" && (c.Audio == "" || c.Pattern != ""):
				return fmt.Errorf("track %q: audio clips need an audio file and no pattern", t.Name)
			case t.Type == "audio":
				if c.Offset < 0 {
					return fmt.Errorf("track %q: audio clip has negative offset", t.Name)
				}
			case c.Audio != "":
				return fmt.Errorf("track %q: only audio tracks can hold audio clips", t.Name)
			default:
				if _, ok := p.Patterns[c.Pattern]; !ok {
					return fmt.Errorf("track %q: clip references missing pattern %q", t.Name, c.Pattern)
				}
			}
			if c.Start < 0 || c.Length <= 0 {
				return fmt.Errorf("track %q: clip at %d has bad length %d", t.Name, c.Start, c.Length)
			}
		}
	}
	return nil
}

// Load reads a project directory.
func Load(dir string) (*Project, error) {
	b, err := os.ReadFile(filepath.Join(dir, "project.toml"))
	if err != nil {
		return nil, err
	}
	var probe struct {
		V int `toml:"format_version"`
	}
	if _, err := toml.Decode(string(b), &probe); err != nil {
		return nil, fmt.Errorf("project.toml: %w", err)
	}
	if probe.V > FormatVersion {
		return nil, fmt.Errorf("project.toml is format %d; this shed understands up to %d. Update shed to open it", probe.V, FormatVersion)
	}
	if probe.V < 1 {
		return nil, errors.New("project.toml: missing format_version")
	}
	p := &Project{BPM: 120, TimeSig: [2]int{4, 4}}
	var raw struct {
		Tracks []toml.Primitive `toml:"tracks"`
	}
	md, err := toml.Decode(string(b), &raw)
	if err != nil {
		return nil, fmt.Errorf("project.toml: %w", err)
	}
	full, err := toml.Decode(string(b), p)
	if err != nil {
		return nil, fmt.Errorf("project.toml: %w", err)
	}
	if und := full.Undecoded(); len(und) > 0 {
		return nil, fmt.Errorf("project.toml: unknown keys %v", und)
	}
	// Decode each track again on top of its defaults (and preset), so a
	// hand-written file only needs the values it changes.
	for i, prim := range raw.Tracks {
		var head Track
		if err := md.PrimitiveDecode(prim, &head); err != nil {
			return nil, fmt.Errorf("project.toml: track %d: %w", i+1, err)
		}
		t := Track{Type: head.Type, Inst: head.Inst, Preset: head.Preset}
		if err := t.inferKind(); err != nil {
			return nil, fmt.Errorf("project.toml: track %d %q: %w", i+1, head.Name, err)
		}
		t.fillDefaults()
		if t.Preset != "" {
			if err := t.applyPreset(t.Preset); err != nil {
				return nil, fmt.Errorf("project.toml: track %d %q: %w", i+1, head.Name, err)
			}
		}
		canon := t.Preset
		var defWave *Wave
		if t.Wave != nil {
			defWave = t.Wave.clone()
		}
		if err := md.PrimitiveDecode(prim, &t); err != nil {
			return nil, fmt.Errorf("project.toml: track %d: %w", i+1, err)
		}
		t.Preset = canon
		if defWave != nil && t.Wave != nil {
			if err := overlayWaveArrays(md, prim, defWave, t.Wave); err != nil {
				return nil, fmt.Errorf("project.toml: track %d %q: %w", i+1, head.Name, err)
			}
		}
		if err := t.inferKind(); err != nil { // the overlay may have set an empty type
			return nil, fmt.Errorf("project.toml: track %d %q: %w", i+1, head.Name, err)
		}
		p.Tracks[i] = t
	}
	p.Patterns = map[string]*seq.Pattern{}
	files, _ := filepath.Glob(filepath.Join(dir, "patterns", "*.toml"))
	for _, f := range files {
		pat, err := loadPattern(f)
		if err != nil {
			return nil, err
		}
		p.Patterns[pat.Name] = pat
	}
	for i := range p.Tracks {
		p.Tracks[i].fillDefaults()
	}
	p.Dir = dir
	p.loadSamples(dir)
	for i := range p.Tracks {
		if p.Tracks[i].Wave != nil {
			p.Tracks[i].Wave.normalize()
		}
	}
	// Hand-written markers may come in any order.
	sort.SliceStable(p.Markers, func(i, j int) bool { return p.Markers[i].Tick < p.Markers[j].Tick })
	return p, p.Validate()
}

type patternFile struct {
	FormatVersion int     `toml:"format_version"`
	Name          string  `toml:"name"`
	Length        int64   `toml:"length"`
	Swing         float64 `toml:"swing"`
	Notes         []struct {
		Tick  int64  `toml:"tick"`
		Len   int64  `toml:"len"`
		Pitch string `toml:"pitch"`
		Vel   int    `toml:"vel"`
	} `toml:"notes"`
}

func loadPattern(path string) (*seq.Pattern, error) {
	var pf patternFile
	md, err := toml.DecodeFile(path, &pf)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if und := md.Undecoded(); len(und) > 0 {
		return nil, fmt.Errorf("%s: unknown keys %v", filepath.Base(path), und)
	}
	want := strings.TrimSuffix(filepath.Base(path), ".toml")
	if pf.Name != want {
		return nil, fmt.Errorf("%s: name %q does not match file name", filepath.Base(path), pf.Name)
	}
	if pf.Length <= 0 {
		return nil, fmt.Errorf("%s: length must be > 0", filepath.Base(path))
	}
	if pf.Swing < 0 || pf.Swing > 1 {
		return nil, fmt.Errorf("%s: swing must be 0-1", filepath.Base(path))
	}
	pat := &seq.Pattern{Name: pf.Name, Len: pf.Length, Swing: pf.Swing}
	for i, n := range pf.Notes {
		pitch, err := ParseNote(n.Pitch)
		if err != nil {
			return nil, fmt.Errorf("%s: note %d: %w", filepath.Base(path), i+1, err)
		}
		if n.Vel == 0 {
			n.Vel = 100
		}
		switch {
		case n.Len <= 0:
			return nil, fmt.Errorf("%s: note %d (%s at tick %d): len must be > 0", filepath.Base(path), i+1, n.Pitch, n.Tick)
		case n.Vel < 1 || n.Vel > 127:
			return nil, fmt.Errorf("%s: note %d (%s at tick %d): vel %d must be 1-127", filepath.Base(path), i+1, n.Pitch, n.Tick, n.Vel)
		case n.Tick < 0 || n.Tick >= pf.Length:
			return nil, fmt.Errorf("%s: note %d (%s): tick %d is outside the pattern (0 to %d)", filepath.Base(path), i+1, n.Pitch, n.Tick, pf.Length-1)
		}
		pat.Notes = append(pat.Notes, seq.Note{Tick: n.Tick, Len: n.Len, Pitch: pitch, Vel: n.Vel})
	}
	return pat, nil
}

// EncodePattern renders a pattern file: stable order, one note per line.
func EncodePattern(p *seq.Pattern) []byte {
	notes := append([]seq.Note(nil), p.Notes...)
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Tick != notes[j].Tick {
			return notes[i].Tick < notes[j].Tick
		}
		return notes[i].Pitch < notes[j].Pitch
	})
	var b bytes.Buffer
	fmt.Fprintf(&b, "format_version = %d\nname = %q\nlength = %d\n", FormatVersion, p.Name, p.Len)
	if p.Swing != 0 {
		fmt.Fprintf(&b, "swing = %s\n", strconv.FormatFloat(p.Swing, 'f', -1, 64))
	}
	b.WriteString("\nnotes = [\n")
	for _, n := range notes {
		fmt.Fprintf(&b, "  { tick = %d, len = %d, pitch = %q, vel = %d },\n", n.Tick, n.Len, NoteName(n.Pitch), n.Vel)
	}
	b.WriteString("]\n")
	return b.Bytes()
}

// Save writes the project atomically (each file via temp + rename) and
// removes pattern files no longer referenced by the project.
func (p *Project) Save(dir string) error {
	p.FormatVersion = FormatVersion
	if err := p.Validate(); err != nil {
		return err
	}
	if p.Dir != "" && p.Dir != dir {
		if err := p.copySamples(p.Dir, dir); err != nil {
			return fmt.Errorf("copying samples: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "patterns"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "samples"), 0o755); err != nil {
		return err
	}
	var b bytes.Buffer
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	if err := enc.Encode(p); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, "project.toml"), b.Bytes()); err != nil {
		return err
	}
	keep := map[string]bool{}
	for name, pat := range p.Patterns {
		if !ValidPatternName(name) || pat.Name != name {
			return fmt.Errorf("bad pattern name %q", name)
		}
		keep[name+".toml"] = true
		if err := writeAtomic(filepath.Join(dir, "patterns", name+".toml"), EncodePattern(pat)); err != nil {
			return err
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "patterns", "*.toml"))
	for _, f := range files {
		if !keep[filepath.Base(f)] {
			os.Remove(f)
		}
	}
	p.Dir = dir
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	// CreateTemp makes the file 0600; keep the old file's mode, or 0644.
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// CompileTrack flattens track i's clips into engine events.
func (p *Project) CompileTrack(i int) []seq.Event {
	t := p.Tracks[i]
	clips := make([]seq.Clip, 0, len(t.Clips))
	if t.Type == "audio" {
		return nil
	}
	for _, c := range t.Clips {
		clips = append(clips, seq.Clip{Start: c.Start, Len: c.Length, Offset: c.Offset, Pattern: p.Patterns[c.Pattern]})
	}
	return seq.Compile(clips)
}

// BuildSong compiles the project into an engine song at sample rate sr.
func (p *Project) BuildSong(sr float64) (*engine.Song, error) {
	s := &engine.Song{
		Timing:    seq.Timing{BPM: p.BPM, SampleRate: sr},
		Master:    dsp.DbToGain(p.MasterDB),
		Loop:      p.Loop.Enabled,
		LoopStart: p.Loop.Start,
		LoopEnd:   p.Loop.End,
		Beats:     p.TimeSig[0],
	}
	for i, t := range p.Tracks {
		in, err := p.NewInstrument(&p.Tracks[i], sr)
		if err != nil {
			return nil, fmt.Errorf("track %q: %w", t.Name, err)
		}
		tr := engine.NewTrack(in, p.CompileTrack(i))
		tr.Audio = p.AudioClips(i)
		tr.VolAuto, tr.PanAuto = p.AutomationOf(i)
		if tr.Inserts, err = BuildEffects(t.Effects, sr, p.BPM); err != nil {
			return nil, fmt.Errorf("track %q: %w", t.Name, err)
		}
		tr.Gain = dsp.DbToGain(t.VolumeDB)
		tr.Pan, tr.Mute, tr.Solo = t.Pan, t.Mute, t.Solo
		s.Tracks = append(s.Tracks, tr)
	}
	var err error
	if s.MasterInserts, err = BuildEffects(p.MasterEffects, sr, p.BPM); err != nil {
		return nil, fmt.Errorf("master: %w", err)
	}
	return s, nil
}
