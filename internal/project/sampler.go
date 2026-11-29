package project

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/internal/wav"
)

// Sampler is the on-disk form of a sampler track's settings.
type Sampler struct {
	File      string  `toml:"file"` // relative to the project dir, e.g. samples/kick.wav
	Root      string  `toml:"root"`
	Mode      string  `toml:"mode"` // chromatic or oneshot
	Start     float64 `toml:"start"`
	Loop      bool    `toml:"loop"`
	LoopStart float64 `toml:"loop_start"`
	LoopEnd   float64 `toml:"loop_end"`
	Attack    float64 `toml:"attack"`
	Decay     float64 `toml:"decay"`
	Sustain   float64 `toml:"sustain"`
	Release   float64 `toml:"release"`
	GainDB    float64 `toml:"gain_db"`
}

// SamplerToDisk converts runtime params to their file form.
func SamplerToDisk(p inst.SamplerParams, file string) *Sampler {
	mode := "oneshot"
	if p.Chromatic {
		mode = "chromatic"
	}
	return &Sampler{File: file, Root: NoteName(p.Root), Mode: mode, Start: p.Start, Loop: p.Loop,
		LoopStart: p.LoopStart, LoopEnd: p.LoopEnd, Attack: p.Attack, Decay: p.Decay,
		Sustain: p.Sustain, Release: p.Release, GainDB: round(dsp.GainToDb(p.Gain), 2)}
}

// Params converts the file form to runtime params.
func (s *Sampler) Params() (inst.SamplerParams, error) {
	root, err := ParseNote(s.Root)
	if err != nil {
		return inst.SamplerParams{}, fmt.Errorf("sampler root: %w", err)
	}
	if s.Mode != "chromatic" && s.Mode != "oneshot" {
		return inst.SamplerParams{}, fmt.Errorf("sampler mode %q (use chromatic or oneshot)", s.Mode)
	}
	if s.Start < 0 || s.Start > 1 || s.LoopStart < 0 || s.LoopEnd > 1 || (s.Loop && s.LoopEnd <= s.LoopStart) {
		return inst.SamplerParams{}, fmt.Errorf("sampler start/loop points must be 0-1 with loop_start < loop_end")
	}
	return inst.SamplerParams{Root: root, Chromatic: s.Mode == "chromatic", Start: s.Start, Loop: s.Loop,
		LoopStart: s.LoopStart, LoopEnd: s.LoopEnd, Attack: s.Attack, Decay: s.Decay,
		Sustain: s.Sustain, Release: s.Release, Gain: dsp.DbToGain(s.GainDB)}, nil
}

var noteChoices = func() []string {
	c := make([]string, 128)
	for i := range c {
		c[i] = NoteName(i)
	}
	return c
}()

func samplerParams(s *Sampler) []InstParam {
	return []InstParam{
		{Param: fx.Param{Name: "Root", Label: "Root note", Min: 0, Max: 127, Step: 1, Choices: noteChoices}, Group: "Sample",
			Get: func() float64 {
				n, _ := ParseNote(s.Root)
				return float64(n)
			},
			Set: func(v float64) { s.Root = NoteName(int(v + 0.5)) }},
		{Param: fx.Param{Name: "Mode", Label: "Mode", Min: 0, Max: 1, Step: 1, Choices: []string{"one-shot", "chromatic"}}, Group: "Sample",
			Get: func() float64 {
				if s.Mode == "chromatic" {
					return 1
				}
				return 0
			},
			Set: func(v float64) {
				s.Mode = "oneshot"
				if v > 0.5 {
					s.Mode = "chromatic"
				}
			}},
		num("Sample", "Start", "", 0, 0.99, 0.01, &s.Start),
		{Param: fx.Param{Name: "Loop", Label: "Loop", Min: 0, Max: 1, Step: 1, Choices: []string{"off", "on"}}, Group: "Loop",
			Get: func() float64 {
				if s.Loop {
					return 1
				}
				return 0
			},
			Set: func(v float64) { s.Loop = v > 0.5 }},
		num("Loop", "Loop start", "", 0, 0.99, 0.01, &s.LoopStart),
		num("Loop", "Loop end", "", 0.01, 1, 0.01, &s.LoopEnd),
		num("Amp", "Attack", "s", 0, 5, 0.01, &s.Attack),
		num("Amp", "Decay", "s", 0, 5, 0.01, &s.Decay),
		num("Amp", "Sustain", "", 0, 1, 0.05, &s.Sustain),
		num("Amp", "Release", "s", 0, 5, 0.01, &s.Release),
		num("Amp", "Gain", "dB", -36, 12, 0.5, &s.GainDB),
	}
}

// loadSamples decodes every sample referenced by sampler tracks into the
// cache. Missing or unreadable files become warnings, not errors, so the
// project still opens.
func (p *Project) loadSamples(dir string) {
	if p.Samples == nil {
		p.Samples = map[string]*inst.Sample{}
	}
	for _, ref := range p.sampleRefs() {
		f := ref.file
		if _, ok := p.Samples[f]; ok {
			continue
		}
		if !localPath(f) {
			continue // Validate rejects it; never read outside the project
		}
		a, err := wav.ReadFile(filepath.Join(dir, f))
		if err != nil {
			p.Warnings = append(p.Warnings, fmt.Sprintf("track %q: couldn't load %s (%v); it will be silent", ref.track, f, err))
			p.Samples[f] = nil
			continue
		}
		p.Samples[f] = &inst.Sample{L: a.L, R: a.R, Rate: float64(a.Rate)}
	}
}

type sampleRef struct{ track, file string }

// sampleRefs lists every audio file the project uses: sampler tracks'
// samples and audio clips.
func (p *Project) sampleRefs() []sampleRef {
	var out []sampleRef
	for _, t := range p.Tracks {
		if t.Sampler != nil && t.Sampler.File != "" {
			out = append(out, sampleRef{t.Name, t.Sampler.File})
		}
		for _, c := range t.Clips {
			if c.Audio != "" {
				out = append(out, sampleRef{t.Name, c.Audio})
			}
		}
	}
	return out
}

// AudioClips returns track i's audio clips for the engine. Clips whose
// file is missing are left out.
func (p *Project) AudioClips(i int) []engine.AudioClip {
	var out []engine.AudioClip
	for _, c := range p.Tracks[i].Clips {
		if s := p.Samples[c.Audio]; c.Audio != "" && s != nil {
			out = append(out, engine.AudioClip{Start: c.Start, Len: c.Length, Offset: c.Offset, L: s.L, R: s.R, Rate: s.Rate})
		}
	}
	return out
}

// SampleTicks is how many ticks sample file rel lasts at the project tempo.
func (p *Project) SampleTicks(rel string) int64 {
	s := p.Samples[rel]
	if s == nil || s.Rate <= 0 {
		return 0
	}
	secs := float64(len(s.L)) / s.Rate
	return int64(math.Ceil(secs * p.BPM / 60 * seq.PPQ))
}

// ImportSample copies a WAV into dir/samples/ (renaming if a different file
// already has that name), decodes it into the cache, and returns its
// project-relative path.
func (p *Project) ImportSample(dir, src string) (string, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	a, err := wav.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%s: %w", filepath.Base(src), err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "samples"), 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	rel := ""
	for i := 0; ; i++ {
		name := base + ".wav"
		if i > 0 {
			name = fmt.Sprintf("%s-%d.wav", base, i)
		}
		rel = filepath.ToSlash(filepath.Join("samples", name))
		dst := filepath.Join(dir, rel)
		existing, err := os.ReadFile(dst)
		if os.IsNotExist(err) {
			if err := writeAtomic(dst, data); err != nil {
				return "", err
			}
			break
		}
		if err == nil && bytes.Equal(existing, data) {
			break // already imported
		}
	}
	if p.Samples == nil {
		p.Samples = map[string]*inst.Sample{}
	}
	if p.Dir == "" {
		p.Dir = dir // an unsaved song's samples live where they were imported
	}
	p.Samples[rel] = &inst.Sample{L: a.L, R: a.R, Rate: float64(a.Rate)}
	return rel, nil
}

// copySamples copies referenced sample files from one project dir to
// another (used by save-as).
func (p *Project) copySamples(from, to string) error {
	for _, ref := range p.sampleRefs() {
		if !localPath(ref.file) {
			return fmt.Errorf("track %q: sample path %q leaves the project folder", ref.track, ref.file)
		}
		src, dst := filepath.Join(from, ref.file), filepath.Join(to, ref.file)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		in, err := os.Open(src)
		if err != nil {
			continue // missing source: already warned on load
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			in.Close()
			return err
		}
		out, err := os.Create(dst)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// localPath reports whether a project-relative file path stays inside the
// project: not absolute, no "..", no volume name. A downloaded song must
// not make shed read or write files elsewhere.
func localPath(f string) bool {
	return f != "" && filepath.IsLocal(filepath.FromSlash(f))
}

func (p *Project) validateSamplePaths() error {
	for _, ref := range p.sampleRefs() {
		if !localPath(ref.file) {
			return fmt.Errorf("track %q: sample path %q must be inside the project folder (like samples/kick.wav)", ref.track, ref.file)
		}
	}
	return nil
}
