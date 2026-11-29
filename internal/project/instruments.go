package project

import (
	"fmt"
	"math"
	"strings"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
)

// Instruments lists the synth instrument names, then the drum kit.
var Instruments = []string{"pluck", "pad", "fm", "wave", "kit", "sampler"}

// Pad is the on-disk form of inst.PadParams.
type Pad struct {
	Pluck
	Spread float64 `toml:"unison_spread_cents"`
	Chorus float64 `toml:"chorus"`
}

// FM is the on-disk form of inst.FMParams.
type FM struct {
	Ratio      float64 `toml:"ratio"`
	Index      float64 `toml:"index"`
	IndexDecay float64 `toml:"index_decay"`
	IndexSus   float64 `toml:"index_sustain"`
	Feedback   float64 `toml:"feedback"`
	Attack     float64 `toml:"attack"`
	Decay      float64 `toml:"decay"`
	Sustain    float64 `toml:"sustain"`
	Release    float64 `toml:"release"`
	GainDB     float64 `toml:"gain_db"`
}

// PadToDisk converts runtime params to their file form.
func PadToDisk(p inst.PadParams) *Pad {
	return &Pad{Pluck: *PluckToDisk(p.PluckParams), Spread: p.Spread, Chorus: p.Chorus}
}

// Params converts the file form to runtime params.
func (p *Pad) Params() (inst.PadParams, error) {
	pp, err := p.Pluck.Params()
	return inst.PadParams{PluckParams: pp, Spread: p.Spread, Chorus: p.Chorus}, err
}

// FMToDisk converts runtime params to their file form.
func FMToDisk(p inst.FMParams) *FM {
	return &FM{Ratio: p.Ratio, Index: p.Index, IndexDecay: p.IndexDecay, IndexSus: p.IndexSus,
		Feedback: p.Feedback, Attack: p.Attack, Decay: p.Decay, Sustain: p.Sustain, Release: p.Release,
		GainDB: round(dsp.GainToDb(p.Gain), 2)}
}

// Params converts the file form to runtime params.
func (f *FM) Params() inst.FMParams {
	return inst.FMParams{Ratio: f.Ratio, Index: f.Index, IndexDecay: f.IndexDecay, IndexSus: f.IndexSus,
		Feedback: f.Feedback, Attack: f.Attack, Decay: f.Decay, Sustain: f.Sustain, Release: f.Release,
		Gain: dsp.DbToGain(f.GainDB)}
}

// NewTrack returns a track with default instrument settings. kind is a
// track type ("synth", "drums") or an instrument name ("pluck", "pad", "fm",
// "kit").
func NewTrack(kind, name string) (Track, error) {
	t := Track{Name: name}
	switch kind {
	case "synth", "pluck":
		t.Type, t.Inst = "synth", "pluck"
	case "pad", "fm", "wave":
		t.Type, t.Inst = "synth", kind
	case "drums", "kit":
		t.Type, t.Inst = "drums", "kit"
	case "sampler":
		t.Type, t.Inst = "sampler", "sampler"
	case "audio":
		t.Type, t.Inst = "audio", "none"
	default:
		return t, fmt.Errorf("unknown track kind %q (use pluck, pad, fm, wave, drums, sampler, or audio)", kind)
	}
	t.fillDefaults()
	return t, nil
}

func (t *Track) fillDefaults() {
	switch {
	case t.Inst == "pluck" && t.Pluck == nil:
		t.Pluck = PluckToDisk(inst.DefaultPluck())
	case t.Inst == "pad" && t.Pad == nil:
		t.Pad = PadToDisk(inst.DefaultPad())
	case t.Inst == "fm" && t.FM == nil:
		t.FM = FMToDisk(inst.DefaultFM())
	case t.Inst == "wave" && t.Wave == nil:
		t.Wave = WaveToDisk(inst.DefaultWave())
	case t.Inst == "kit" && t.Kit == nil:
		t.Kit = KitToDisk(inst.DefaultKit())
	case t.Inst == "sampler" && t.Sampler == nil:
		t.Sampler = SamplerToDisk(inst.DefaultSampler(), "")
	}
}

// SetInstrument swaps a synth track's instrument, keeping clips and mixer.
func (t *Track) SetInstrument(name string) error {
	if t.Type != "synth" || name == "kit" {
		return fmt.Errorf("only synth tracks can switch instrument (pluck, pad, fm, wave)")
	}
	switch name {
	case "pluck", "pad", "fm", "wave":
	default:
		return fmt.Errorf("unknown instrument %q (use pluck, pad, fm, or wave)", name)
	}
	t.Inst, t.Preset = name, ""
	t.Pluck, t.Pad, t.FM, t.Wave = nil, nil, nil, nil
	t.fillDefaults()
	return nil
}

// RuntimeParams returns the instrument's runtime parameter struct
// (inst.PluckParams, inst.PadParams, inst.FMParams, or inst.KitParams).
func (t *Track) RuntimeParams() (any, error) {
	switch t.Inst {
	case "pluck":
		return t.Pluck.Params()
	case "pad":
		return t.Pad.Params()
	case "fm":
		return t.FM.Params(), nil
	case "wave":
		return t.Wave.Params()
	case "kit":
		return t.Kit.Params()
	case "sampler":
		return t.Sampler.Params()
	case "none":
		return nil, nil
	}
	return nil, fmt.Errorf("unknown instrument %q", t.Inst)
}

// NewInstrument builds track t's instrument at sample rate sr, using the
// project's sample cache for sampler tracks.
func (p *Project) NewInstrument(t *Track, sr float64) (inst.Instrument, error) {
	if t.Inst == "sampler" {
		sp, err := t.Sampler.Params()
		if err != nil {
			return nil, err
		}
		return inst.NewSampler(sr, sp, p.Samples[t.Sampler.File]), nil
	}
	if t.Inst == "none" {
		return inst.None{}, nil
	}
	if t.Inst == "wave" {
		wp, err := t.Wave.Params()
		if err != nil {
			return nil, err
		}
		return inst.NewWave(sr, p.BPM, wp), nil
	}
	return t.NewInstrument(sr)
}

// NewInstrument builds the track's instrument at sample rate sr. Sampler
// tracks need the project's sample cache: use Project.NewInstrument.
func (t *Track) NewInstrument(sr float64) (inst.Instrument, error) {
	rp, err := t.RuntimeParams()
	if err != nil {
		return nil, err
	}
	switch p := rp.(type) {
	case inst.PluckParams:
		return inst.NewPluck(sr, p), nil
	case inst.PadParams:
		return inst.NewPad(sr, p), nil
	case inst.FMParams:
		return inst.NewFM(sr, p), nil
	case inst.KitParams:
		return inst.NewKit(sr, p), nil
	case inst.SamplerParams:
		return inst.NewSampler(sr, p, nil), nil
	case inst.WaveParams:
		return inst.NewWave(sr, 120, p), nil
	}
	return nil, fmt.Errorf("unknown instrument %q", t.Inst)
}

// ---- generic parameter access for the instrument panel -----------------

// InstParam is one editable instrument control.
type InstParam struct {
	fx.Param
	Group string
	Get   func() float64
	Set   func(float64)
}

var waves = []string{"sine", "saw", "square", "tri"}

func waveParam(group, label string, w *string) InstParam {
	return InstParam{Param: fx.Param{Name: label, Label: label, Min: 0, Max: 3, Step: 1, Choices: waves}, Group: group,
		Get: func() float64 {
			for i, n := range waves {
				if n == *w {
					return float64(i)
				}
			}
			return 0
		},
		Set: func(v float64) { *w = waves[int(math.Round(v))] }}
}

func num(group, label, unit string, lo, hi, step float64, p *float64) InstParam {
	return InstParam{Param: fx.Param{Name: label, Label: label, Unit: unit, Min: lo, Max: hi, Step: step}, Group: group,
		Get: func() float64 { return *p }, Set: func(v float64) { *p = v }}
}

func pluckParams(p *Pluck) []InstParam {
	return []InstParam{
		waveParam("Osc", "Osc 1", &p.Osc1),
		waveParam("Osc", "Osc 2", &p.Osc2),
		num("Osc", "Osc 2 detune", "cents", -1200, 1200, 1, &p.Detune),
		num("Osc", "Osc mix", "", 0, 1, 0.05, &p.Mix),
		num("Filter", "Cutoff", "Hz", 20, 18000, 10, &p.Cutoff),
		num("Filter", "Resonance", "", 0, 0.95, 0.05, &p.Res),
		num("Filter", "Env amount", "oct", -6, 8, 0.25, &p.EnvAmt),
		num("Filter", "Env attack", "s", 0, 5, 0.01, &p.FAttack),
		num("Filter", "Env decay", "s", 0, 5, 0.01, &p.FDecay),
		num("Filter", "Env sustain", "", 0, 1, 0.05, &p.FSustain),
		num("Filter", "Env release", "s", 0, 5, 0.01, &p.FRelease),
		num("Amp", "Attack", "s", 0, 5, 0.01, &p.Attack),
		num("Amp", "Decay", "s", 0, 5, 0.01, &p.Decay),
		num("Amp", "Sustain", "", 0, 1, 0.05, &p.Sustain),
		num("Amp", "Release", "s", 0, 5, 0.01, &p.Release),
		num("Amp", "Gain", "dB", -36, 6, 0.5, &p.GainDB),
	}
}

// Params lists the editable controls of the track's instrument.
func (t *Track) Params() []InstParam {
	switch t.Inst {
	case "pluck":
		return pluckParams(t.Pluck)
	case "pad":
		return append(pluckParams(&t.Pad.Pluck),
			num("Pad", "Unison spread", "cents", 0, 50, 1, &t.Pad.Spread),
			num("Pad", "Chorus", "", 0, 1, 0.05, &t.Pad.Chorus))
	case "fm":
		f := t.FM
		return []InstParam{
			num("FM", "Ratio", ":1", 0.25, 16, 0.25, &f.Ratio),
			num("FM", "Index", "", 0, 12, 0.1, &f.Index),
			num("FM", "Index decay", "s", 0.01, 5, 0.01, &f.IndexDecay),
			num("FM", "Index sustain", "", 0, 1, 0.05, &f.IndexSus),
			num("FM", "Feedback", "", 0, 1, 0.05, &f.Feedback),
			num("Amp", "Attack", "s", 0, 5, 0.01, &f.Attack),
			num("Amp", "Decay", "s", 0, 5, 0.01, &f.Decay),
			num("Amp", "Sustain", "", 0, 1, 0.05, &f.Sustain),
			num("Amp", "Release", "s", 0, 5, 0.01, &f.Release),
			num("Amp", "Gain", "dB", -36, 6, 0.5, &f.GainDB),
		}
	case "sampler":
		return samplerParams(t.Sampler)
	case "wave":
		return waveParams(t.Wave)
	case "kit":
		k := t.Kit
		out := []InstParam{num("Kit", "Kit gain", "dB", -36, 6, 0.5, &k.GainDB)}
		for i, pc := range k.Pieces() {
			g := inst.PieceInfo[i].Label
			pc := pc
			out = append(out,
				num(g, g+" tune", "st", -24, 24, 0.5, &pc.Tune),
				num(g, g+" decay", "x", 0.1, 4, 0.05, &pc.Decay),
				num(g, g+" level", "dB", -36, 6, 0.5, &pc.LevelDB),
				InstParam{Param: fx.Param{Name: g + " mute", Label: g + " mute", Min: 0, Max: 1, Step: 1, Choices: []string{"off", "on"}}, Group: g,
					Get: func() float64 {
						if pc.Mute {
							return 1
						}
						return 0
					},
					Set: func(v float64) { pc.Mute = v > 0.5 }})
		}
		return out
	}
	return nil
}

// ---- presets -----------------------------------------------------------

// Preset is a named starting point for an instrument.
type Preset struct {
	Name  string
	Apply func(t *Track)
}

func pluckPreset(name string, f func(*inst.PluckParams)) Preset {
	return Preset{name, func(t *Track) {
		p := inst.DefaultPluck()
		f(&p)
		t.Pluck = PluckToDisk(p)
	}}
}

func padPreset(name string, f func(*inst.PadParams)) Preset {
	return Preset{name, func(t *Track) {
		p := inst.DefaultPad()
		f(&p)
		t.Pad = PadToDisk(p)
	}}
}

func fmPreset(name string, f func(*inst.FMParams)) Preset {
	return Preset{name, func(t *Track) {
		p := inst.DefaultFM()
		f(&p)
		t.FM = FMToDisk(p)
	}}
}

func kitPreset(name string, f func(*inst.KitParams)) Preset {
	return Preset{name, func(t *Track) {
		p := inst.DefaultKit()
		f(&p)
		t.Kit = KitToDisk(p)
	}}
}

// Presets lists the presets for an instrument.
func Presets(instrument string) []Preset {
	switch instrument {
	case "pluck":
		return []Preset{
			pluckPreset("Pluck", func(*inst.PluckParams) {}),
			pluckPreset("Sub bass", func(p *inst.PluckParams) {
				p.Osc1, p.Osc2, p.Mix, p.Cutoff, p.EnvAmt, p.Res = dsp.Sine, dsp.Triangle, 0.3, 400, 1, 0
				p.Decay, p.Sustain, p.Release = 0.3, 0.8, 0.1
			}),
			pluckPreset("Acid", func(p *inst.PluckParams) {
				p.Osc1, p.Mix, p.Cutoff, p.Res, p.EnvAmt = dsp.Saw, 0, 250, 0.85, 5
				p.FDecay, p.FSustain, p.Sustain = 0.18, 0, 0.7
			}),
			pluckPreset("Square lead", func(p *inst.PluckParams) {
				p.Osc1, p.Osc2, p.Detune, p.Mix, p.Cutoff, p.EnvAmt = dsp.Square, dsp.Square, 1200, 0.25, 2500, 1
				p.Sustain, p.Release = 0.85, 0.2
			}),
			pluckPreset("Soft keys", func(p *inst.PluckParams) {
				p.Osc1, p.Osc2, p.Mix, p.Cutoff, p.EnvAmt = dsp.Triangle, dsp.Sine, 0.4, 1200, 1.5
				p.Attack, p.Decay, p.Sustain, p.Release = 0.005, 1.5, 0.25, 0.5
			}),
		}
	case "pad":
		return []Preset{
			padPreset("Warm pad", func(*inst.PadParams) {}),
			padPreset("Strings", func(p *inst.PadParams) {
				p.Attack, p.Release, p.Cutoff, p.Spread, p.Chorus = 0.25, 0.8, 2800, 20, 0.6
			}),
			padPreset("Glass", func(p *inst.PadParams) {
				p.Osc1, p.Osc2, p.Detune, p.Cutoff, p.Spread, p.Chorus = dsp.Triangle, dsp.Sine, 1902, 5000, 8, 0.8
			}),
			padPreset("Dark drone", func(p *inst.PadParams) {
				p.Cutoff, p.Res, p.Attack, p.Release, p.Spread = 450, 0.4, 2, 3, 30
			}),
		}
	case "fm":
		return []Preset{
			fmPreset("E-piano", func(*inst.FMParams) {}),
			fmPreset("Bell", func(p *inst.FMParams) {
				p.Ratio, p.Index, p.IndexDecay, p.IndexSus, p.Decay, p.Sustain, p.Release = 3.5, 4, 2, 0.2, 3, 0, 2
			}),
			fmPreset("FM bass", func(p *inst.FMParams) {
				p.Ratio, p.Index, p.IndexDecay, p.IndexSus, p.Feedback, p.Sustain = 1, 5, 0.15, 0.1, 0.3, 0.6
			}),
			fmPreset("Marimba", func(p *inst.FMParams) {
				p.Ratio, p.Index, p.IndexDecay, p.Decay, p.Sustain, p.Release = 4, 2.5, 0.05, 0.5, 0, 0.3
			}),
		}
	case "wave":
		return wavePresets()
	case "sampler":
		keep := func(name string, f func(*inst.SamplerParams)) Preset {
			return Preset{name, func(t *Track) {
				p := inst.DefaultSampler()
				f(&p)
				file := t.Sampler.File
				t.Sampler = SamplerToDisk(p, file)
			}}
		}
		return []Preset{
			keep("Chromatic", func(*inst.SamplerParams) {}),
			keep("One-shot", func(p *inst.SamplerParams) { p.Chromatic, p.Release = false, 0.05 }),
			keep("Looped pad", func(p *inst.SamplerParams) {
				p.Loop, p.LoopStart, p.LoopEnd, p.Attack, p.Release = true, 0.2, 0.8, 0.3, 1
			}),
		}
	case "kit":
		return []Preset{
			kitPreset("Default", func(*inst.KitParams) {}),
			kitPreset("Tight", func(p *inst.KitParams) {
				for i := range p.Pieces {
					p.Pieces[i].Decay = 0.6
				}
			}),
			kitPreset("Boomy", func(p *inst.KitParams) {
				p.Pieces[inst.Kick].Decay, p.Pieces[inst.Kick].Tune = 2, -3
				p.Pieces[inst.TomLow].Decay, p.Pieces[inst.TomHigh].Decay = 1.8, 1.6
			}),
			kitPreset("Lo-fi", func(p *inst.KitParams) {
				for i := range p.Pieces {
					p.Pieces[i].Tune = -5
				}
				p.Pieces[inst.Hat].Decay = 1.6
			}),
		}
	}
	return nil
}

// inferKind fills type from instrument (or instrument from type), so a
// hand-written track can give just one of them.
func (t *Track) inferKind() error {
	byInst := map[string]string{"pluck": "synth", "pad": "synth", "fm": "synth", "wave": "synth", "kit": "drums", "sampler": "sampler", "none": "audio"}
	byType := map[string]string{"synth": "pluck", "drums": "kit", "sampler": "sampler", "audio": "none"}
	switch {
	case t.Inst == "" && t.Type == "":
		return fmt.Errorf("needs an instrument (pluck, pad, fm, wave, kit, sampler) or type audio")
	case t.Inst == "":
		t.Inst = byType[t.Type]
	case t.Type == "":
		t.Type = byInst[t.Inst]
	}
	return nil
}

// applyPreset sets the instrument block from a named preset.
func (t *Track) applyPreset(name string) error {
	var names []string
	for _, pr := range Presets(t.Inst) {
		if strings.EqualFold(pr.Name, name) {
			pr.Apply(t)
			t.Preset = pr.Name
			return nil
		}
		names = append(names, pr.Name)
	}
	if len(names) == 0 {
		return fmt.Errorf("instrument %q has no presets", t.Inst)
	}
	return fmt.Errorf("unknown %s preset %q (have %s)", t.Inst, name, strings.Join(names, ", "))
}
