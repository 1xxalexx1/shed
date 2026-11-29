package project

import (
	"github.com/BurntSushi/toml"

	"fmt"
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
)

// WaveOsc is the on-disk form of inst.WaveOsc.
type WaveOsc struct {
	On         bool    `toml:"on"`
	Table      string  `toml:"table"`
	Position   float64 `toml:"position"`
	Octave     int     `toml:"octave"`
	Semi       int     `toml:"semi"`
	Fine       float64 `toml:"fine_cents"`
	Level      float64 `toml:"level"`
	Pan        float64 `toml:"pan"`
	Unison     int     `toml:"unison"`
	Detune     float64 `toml:"detune_cents"`
	Spread     float64 `toml:"stereo_spread"`
	Warp       string  `toml:"warp"`
	WarpAmount float64 `toml:"warp_amount"`
}

// WaveEnv is an ADSR on disk.
type WaveEnv struct {
	Attack  float64 `toml:"attack"`
	Decay   float64 `toml:"decay"`
	Sustain float64 `toml:"sustain"`
	Release float64 `toml:"release"`
}

// WaveLFO is an LFO on disk.
type WaveLFO struct {
	Shape     string  `toml:"shape"`
	Rate      float64 `toml:"rate_hz"`
	Sync      string  `toml:"sync"`
	Retrigger bool    `toml:"retrigger"`
}

// WaveMod is one mod-matrix slot on disk.
type WaveMod struct {
	Source string  `toml:"source"`
	Dest   string  `toml:"dest"`
	Amount float64 `toml:"amount"`
}

// Wave is the on-disk form of inst.WaveParams.
type Wave struct {
	Osc       []WaveOsc `toml:"osc"`
	Sub       float64   `toml:"sub"`
	Noise     float64   `toml:"noise"`
	Filter    string    `toml:"filter"`
	Cutoff    float64   `toml:"cutoff"`
	Resonance float64   `toml:"resonance"`
	Drive     float64   `toml:"drive"`
	KeyTrack  float64   `toml:"key_track"`
	Mono      bool      `toml:"mono"`
	Glide     float64   `toml:"glide"`
	GainDB    float64   `toml:"gain_db"`
	Env       []WaveEnv `toml:"env"` // env 1 is the amp envelope
	LFO       []WaveLFO `toml:"lfo"`
	Mod       []WaveMod `toml:"mod"`
}

func nameAt(names []string, i int) string {
	if i >= 0 && i < len(names) {
		return names[i]
	}
	return names[0]
}

func indexOf(what string, names []string, s string) (int, error) {
	for i, n := range names {
		if n == s {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown %s %q (one of %v)", what, s, names)
}

// WaveToDisk converts runtime params to their file form.
func WaveToDisk(p inst.WaveParams) *Wave {
	w := &Wave{Sub: p.SubLevel, Noise: p.NoiseLevel, Filter: nameAt(inst.FilterNames, p.Filter),
		Cutoff: p.Cutoff, Resonance: p.Res, Drive: p.Drive, KeyTrack: p.KeyTrack,
		Mono: p.Mono, Glide: p.Glide, GainDB: round(dsp.GainToDb(p.Gain), 2)}
	for _, o := range p.Osc {
		w.Osc = append(w.Osc, WaveOsc{On: o.On, Table: nameAt(inst.WavetableNames, o.Table), Position: o.Pos,
			Octave: o.Oct, Semi: o.Semi, Fine: o.Fine, Level: o.Level, Pan: o.Pan, Unison: o.Unison,
			Detune: o.Detune, Spread: o.Spread, Warp: nameAt(inst.WarpNames, o.Warp), WarpAmount: o.WarpAmt})
	}
	for _, e := range p.Env {
		w.Env = append(w.Env, WaveEnv{e.Attack, e.Decay, e.Sustain, e.Release})
	}
	for _, l := range p.LFO {
		w.LFO = append(w.LFO, WaveLFO{Shape: nameAt(inst.LFOShapeNames, l.Shape), Rate: l.Rate,
			Sync: nameAt(inst.LFOSyncNames, l.Sync), Retrigger: l.Retrig})
	}
	for _, m := range p.Mod {
		w.Mod = append(w.Mod, WaveMod{nameAt(inst.ModSourceNames, m.Src), nameAt(inst.ModDestNames, m.Dst), m.Amount})
	}
	return w
}

// normalize pads a hand-written mod matrix to every slot, so the panel
// can edit all of them.
func (w *Wave) normalize() {
	for len(w.Mod) < inst.ModSlots {
		w.Mod = append(w.Mod, WaveMod{Source: "none", Dest: "none"})
	}
}

// Params converts the file form to runtime params.
func (w *Wave) Params() (inst.WaveParams, error) {
	var p inst.WaveParams
	if len(w.Osc) != 2 || len(w.Env) != 3 || len(w.LFO) != 2 || len(w.Mod) > inst.ModSlots {
		return p, fmt.Errorf("wave synth needs 2 [[osc]], 3 [[env]], 2 [[lfo]] and at most %d [[mod]] tables", inst.ModSlots)
	}
	var err error
	if p.Filter, err = indexOf("filter", inst.FilterNames, w.Filter); err != nil {
		return p, err
	}
	for i, o := range w.Osc {
		q := &p.Osc[i]
		if q.Table, err = indexOf("wavetable", inst.WavetableNames, o.Table); err != nil {
			return p, err
		}
		if q.Warp, err = indexOf("warp", inst.WarpNames, o.Warp); err != nil {
			return p, err
		}
		if o.Unison < 1 || o.Unison > inst.MaxUnison {
			return p, fmt.Errorf("osc %d: unison must be 1-%d", i+1, inst.MaxUnison)
		}
		q.On, q.Pos, q.Oct, q.Semi, q.Fine, q.Level, q.Pan = o.On, o.Position, o.Octave, o.Semi, o.Fine, o.Level, o.Pan
		q.Unison, q.Detune, q.Spread, q.WarpAmt = o.Unison, o.Detune, o.Spread, o.WarpAmount
	}
	for i, e := range w.Env {
		p.Env[i] = inst.EnvParams{Attack: e.Attack, Decay: e.Decay, Sustain: e.Sustain, Release: e.Release}
	}
	for i, l := range w.LFO {
		q := &p.LFO[i]
		if q.Shape, err = indexOf("lfo shape", inst.LFOShapeNames, l.Shape); err != nil {
			return p, err
		}
		if q.Sync, err = indexOf("lfo sync", inst.LFOSyncNames, l.Sync); err != nil {
			return p, err
		}
		q.Rate, q.Retrig = l.Rate, l.Retrigger
	}
	for i, m := range w.Mod {
		q := &p.Mod[i]
		if q.Src, err = indexOf("mod source", inst.ModSourceNames, m.Source); err != nil {
			return p, err
		}
		if q.Dst, err = indexOf("mod destination", inst.ModDestNames, m.Dest); err != nil {
			return p, err
		}
		q.Amount = math.Max(-1, math.Min(1, m.Amount))
	}
	p.SubLevel, p.NoiseLevel, p.Cutoff, p.Res, p.Drive, p.KeyTrack = w.Sub, w.Noise, w.Cutoff, w.Resonance, w.Drive, w.KeyTrack
	p.Mono, p.Glide, p.Gain = w.Mono, w.Glide, dsp.DbToGain(w.GainDB)
	return p, nil
}

func choice(group, label string, names []string, s *string) InstParam {
	return InstParam{Param: fx.Param{Name: label, Label: label, Min: 0, Max: float64(len(names) - 1), Step: 1, Choices: names}, Group: group,
		Get: func() float64 {
			for i, n := range names {
				if n == *s {
					return float64(i)
				}
			}
			return 0
		},
		Set: func(v float64) { *s = names[min(len(names)-1, max(0, int(math.Round(v))))] }}
}

func toggle(group, label string, b *bool) InstParam {
	return InstParam{Param: fx.Param{Name: label, Label: label, Min: 0, Max: 1, Step: 1, Choices: []string{"off", "on"}}, Group: group,
		Get: func() float64 {
			if *b {
				return 1
			}
			return 0
		},
		Set: func(v float64) { *b = v > 0.5 }}
}

func integer(group, label, unit string, lo, hi int, n *int) InstParam {
	return InstParam{Param: fx.Param{Name: label, Label: label, Unit: unit, Min: float64(lo), Max: float64(hi), Step: 1}, Group: group,
		Get: func() float64 { return float64(*n) },
		Set: func(v float64) { *n = int(math.Round(v)) }}
}

func waveParams(w *Wave) []InstParam {
	var out []InstParam
	for i := range w.Osc {
		o := &w.Osc[i]
		g := fmt.Sprintf("Osc %d", i+1)
		out = append(out,
			toggle(g, "On", &o.On),
			choice(g, "Wavetable", inst.WavetableNames, &o.Table),
			num(g, "Position", "", 0, 1, 0.02, &o.Position),
			integer(g, "Octave", "", -3, 3, &o.Octave),
			integer(g, "Semitone", "", -12, 12, &o.Semi),
			num(g, "Fine", "cents", -100, 100, 1, &o.Fine),
			num(g, "Level", "", 0, 1, 0.05, &o.Level),
			num(g, "Pan", "", -1, 1, 0.05, &o.Pan),
			integer(g, "Unison", "voices", 1, inst.MaxUnison, &o.Unison),
			num(g, "Detune", "cents", 0, 100, 1, &o.Detune),
			num(g, "Stereo spread", "", 0, 1, 0.05, &o.Spread),
			choice(g, "Warp", inst.WarpNames, &o.Warp),
			num(g, "Warp amount", "", 0, 1, 0.02, &o.WarpAmount))
	}
	out = append(out,
		num("Extra", "Sub", "", 0, 1, 0.05, &w.Sub),
		num("Extra", "Noise", "", 0, 1, 0.05, &w.Noise),
		choice("Filter", "Mode", inst.FilterNames, &w.Filter),
		num("Filter", "Cutoff", "Hz", 20, 18000, 10, &w.Cutoff),
		num("Filter", "Resonance", "", 0, 0.95, 0.05, &w.Resonance),
		num("Filter", "Drive", "", 0, 1, 0.05, &w.Drive),
		num("Filter", "Key track", "", 0, 1, 0.05, &w.KeyTrack))
	envNames := []string{"Env 1 amp", "Env 2", "Env 3"}
	for i := range w.Env {
		e := &w.Env[i]
		g := envNames[min(i, 2)]
		out = append(out,
			num(g, "Attack", "s", 0, 10, 0.01, &e.Attack),
			num(g, "Decay", "s", 0, 10, 0.01, &e.Decay),
			num(g, "Sustain", "", 0, 1, 0.05, &e.Sustain),
			num(g, "Release", "s", 0, 10, 0.01, &e.Release))
	}
	for i := range w.LFO {
		l := &w.LFO[i]
		g := fmt.Sprintf("LFO %d", i+1)
		out = append(out,
			choice(g, "Shape", inst.LFOShapeNames, &l.Shape),
			num(g, "Rate", "Hz", 0.01, 30, 0.05, &l.Rate),
			choice(g, "Tempo sync", inst.LFOSyncNames, &l.Sync),
			toggle(g, "Retrigger", &l.Retrigger))
	}
	for i := range w.Mod {
		m := &w.Mod[i]
		g := fmt.Sprintf("Mod %d", i+1)
		out = append(out,
			choice(g, "Source", inst.ModSourceNames, &m.Source),
			choice(g, "Destination", inst.ModDestNames, &m.Dest),
			num(g, "Amount", "", -1, 1, 0.02, &m.Amount))
	}
	out = append(out,
		toggle("Voice", "Mono / legato", &w.Mono),
		num("Voice", "Glide", "s", 0, 2, 0.01, &w.Glide),
		num("Voice", "Gain", "dB", -36, 6, 0.5, &w.GainDB))
	return out
}

func wavePreset(name string, f func(*inst.WaveParams)) Preset {
	return Preset{name, func(t *Track) {
		p := inst.DefaultWave()
		f(&p)
		t.Wave = WaveToDisk(p)
	}}
}

func noMods(p *inst.WaveParams) { p.Mod = [inst.ModSlots]inst.ModSlot{} }

func wavePresets() []Preset {
	return []Preset{
		wavePreset("Init", func(*inst.WaveParams) {}),
		wavePreset("Supersaw", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Pos: 0.67, Level: 0.8, Unison: 8, Detune: 38, Spread: 1}
			p.Osc[1] = inst.WaveOsc{On: true, Pos: 0.67, Oct: 1, Level: 0.35, Unison: 6, Detune: 25, Spread: 0.8}
			p.Filter, p.Cutoff, p.Res, p.Drive = inst.FiltLP12, 5000, 0.1, 0
			p.Env[0] = inst.EnvParams{Attack: 0.01, Decay: 0.5, Sustain: 0.85, Release: 0.4}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcEnv2, Dst: inst.DstCutoff, Amount: 0.15}
			p.Gain = 0.25
		}),
		wavePreset("Reese bass", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Pos: 0.67, Oct: -1, Level: 0.8, Unison: 2, Detune: 28, Spread: 0.3}
			p.Osc[1] = inst.WaveOsc{On: true, Pos: 0.67, Oct: -1, Fine: 9, Level: 0.6, Unison: 1}
			p.SubLevel, p.Filter, p.Cutoff, p.Res, p.Drive, p.KeyTrack = 0.5, inst.FiltLP24, 450, 0.3, 0.45, 0.2
			p.LFO[0] = inst.LFOParams{Shape: inst.LFOSine, Rate: 0.25}
			p.Env[0] = inst.EnvParams{Attack: 0.005, Decay: 0.2, Sustain: 1, Release: 0.15}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstCutoff, Amount: 0.12}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstOsc1Detune, Amount: 0.4}
			p.Mono, p.Glide = true, 0.04
			p.Gain = 0.8
		}),
		wavePreset("Wobble", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Table: 3, Pos: 0.2, Oct: -1, Level: 0.8, Unison: 2, Detune: 12, Spread: 0.4}
			p.Osc[1] = inst.WaveOsc{On: true, Table: 0, Pos: 1, Oct: -2, Level: 0.5, Unison: 1}
			p.SubLevel, p.Filter, p.Cutoff, p.Res, p.Drive = 0.6, inst.FiltLP24, 250, 0.55, 0.5
			p.LFO[0] = inst.LFOParams{Shape: inst.LFOTri, Rate: 2, Sync: 6, Retrig: true} // 1/8
			p.Env[0] = inst.EnvParams{Attack: 0.005, Decay: 0.2, Sustain: 1, Release: 0.1}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstCutoff, Amount: 0.55}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstOsc1Pos, Amount: 0.5}
			p.Mono, p.Glide = true, 0.03
			p.Gain = 0.8
		}),
		wavePreset("Vowel lead", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Table: 3, Pos: 0.1, Level: 0.9, Unison: 3, Detune: 10, Spread: 0.5}
			p.Osc[1].On = false
			p.Filter, p.Cutoff, p.Res, p.Drive = inst.FiltLP12, 5000, 0.1, 0.2
			p.LFO[0] = inst.LFOParams{Shape: inst.LFOTri, Rate: 0.35}
			p.LFO[1] = inst.LFOParams{Shape: inst.LFOSine, Rate: 5.5, Retrig: true}
			p.Env[2] = inst.EnvParams{Attack: 0.6, Decay: 1, Sustain: 1, Release: 0.3}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstOsc1Pos, Amount: 0.45}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcLFO2, Dst: inst.DstOsc1Pitch, Amount: 0.006} // vibrato
			p.Mod[2] = inst.ModSlot{Src: inst.SrcEnv3, Dst: inst.DstVolume, Amount: 0.2}      // swells in
			p.Mono, p.Glide = true, 0.08
			p.Gain = 0.8
		}),
		wavePreset("Evolving pad", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Table: 2, Pos: 0.2, Level: 0.7, Unison: 6, Detune: 22, Spread: 0.9}
			p.Osc[1] = inst.WaveOsc{On: true, Table: 7, Pos: 0.1, Oct: 1, Level: 0.4, Unison: 4, Detune: 14, Spread: 1}
			p.Filter, p.Cutoff, p.Res = inst.FiltLP12, 2400, 0.15
			p.Env[0] = inst.EnvParams{Attack: 1.2, Decay: 1, Sustain: 0.9, Release: 2.5}
			p.Env[2] = inst.EnvParams{Attack: 4, Decay: 2, Sustain: 1, Release: 2}
			p.LFO[1] = inst.LFOParams{Shape: inst.LFOSine, Rate: 0.11}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcEnv3, Dst: inst.DstOsc1Pos, Amount: 0.7}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcLFO2, Dst: inst.DstOsc2Pos, Amount: 0.4}
			p.Mod[2] = inst.ModSlot{Src: inst.SrcLFO2, Dst: inst.DstPan, Amount: 0.2}
			p.Gain = 0.3
		}),
		wavePreset("Sync lead", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Pos: 0.67, Level: 0.9, Unison: 2, Detune: 8, Spread: 0.4, Warp: inst.WarpSync, WarpAmt: 0.15}
			p.Osc[1].On = false
			p.Filter, p.Cutoff, p.Drive = inst.FiltLP12, 7000, 0.3
			p.Env[1] = inst.EnvParams{Attack: 0.001, Decay: 0.6, Sustain: 0.1, Release: 0.3}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcEnv2, Dst: inst.DstOsc1Warp, Amount: 0.6}
			p.Mono, p.Glide = true, 0.05
			p.Gain = 0.8
		}),
		wavePreset("Digital pluck", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Table: 6, Pos: 0, Level: 0.9, Unison: 2, Detune: 6, Spread: 0.6}
			p.Osc[1] = inst.WaveOsc{On: true, Table: 1, Pos: 0.5, Oct: 1, Level: 0.3, Unison: 1}
			p.Filter, p.Cutoff, p.Res = inst.FiltLP12, 1500, 0.3
			p.Env[0] = inst.EnvParams{Attack: 0.001, Decay: 0.5, Sustain: 0, Release: 0.3}
			p.Env[1] = inst.EnvParams{Attack: 0.001, Decay: 0.25, Sustain: 0, Release: 0.2}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcEnv2, Dst: inst.DstOsc1Pos, Amount: 0.8}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcEnv2, Dst: inst.DstCutoff, Amount: 0.5}
			p.Mod[2] = inst.ModSlot{Src: inst.SrcRandom, Dst: inst.DstPan, Amount: 0.3}
		}),
		wavePreset("FM growl", func(p *inst.WaveParams) {
			p.Osc[0] = inst.WaveOsc{On: true, Pos: 0.33, Oct: -1, Level: 0.9, Unison: 1, Warp: inst.WarpFM, WarpAmt: 0.25}
			p.Osc[1] = inst.WaveOsc{On: true, Pos: 0, Oct: -1, Semi: 7, Level: 0, Unison: 1} // silent modulator
			p.SubLevel, p.Filter, p.Cutoff, p.Res, p.Drive = 0.5, inst.FiltLP24, 1800, 0.35, 0.6
			p.LFO[0] = inst.LFOParams{Shape: inst.LFOSaw, Rate: 2, Sync: 5, Retrig: true} // 1/4
			p.Env[0] = inst.EnvParams{Attack: 0.005, Decay: 0.2, Sustain: 1, Release: 0.1}
			noMods(p)
			p.Mod[0] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstOsc1Warp, Amount: -0.25}
			p.Mod[1] = inst.ModSlot{Src: inst.SrcLFO1, Dst: inst.DstCutoff, Amount: -0.3}
			p.Mono, p.Glide = true, 0.03
			p.Gain = 0.8
		}),
	}
}

func (w *Wave) clone() *Wave {
	c := *w
	c.Osc = append([]WaveOsc(nil), w.Osc...)
	c.Env = append([]WaveEnv(nil), w.Env...)
	c.LFO = append([]WaveLFO(nil), w.LFO...)
	c.Mod = append([]WaveMod(nil), w.Mod...)
	return &c
}

// overlayWaveArrays redoes the wave synth's osc/env/lfo/mod arrays so each
// entry in the file changes only the keys it gives, on top of the default
// (or preset) entry at the same position. Without this an entry like
// [[tracks.wave.osc]] table = "vowel" would zero every other key.
func overlayWaveArrays(md toml.MetaData, prim toml.Primitive, def, w *Wave) error {
	var raw struct {
		Wave struct {
			Osc []toml.Primitive `toml:"osc"`
			Env []toml.Primitive `toml:"env"`
			LFO []toml.Primitive `toml:"lfo"`
			Mod []toml.Primitive `toml:"mod"`
		} `toml:"wave"`
	}
	if err := md.PrimitiveDecode(prim, &raw); err != nil {
		return err
	}
	var err error
	if raw.Wave.Osc != nil {
		w.Osc, err = overlay(md, raw.Wave.Osc, def.Osc)
	}
	if err == nil && raw.Wave.Env != nil {
		w.Env, err = overlay(md, raw.Wave.Env, def.Env)
	}
	if err == nil && raw.Wave.LFO != nil {
		w.LFO, err = overlay(md, raw.Wave.LFO, def.LFO)
	}
	if err == nil && raw.Wave.Mod != nil {
		w.Mod, err = overlay(md, raw.Wave.Mod, def.Mod)
	}
	return err
}

func overlay[T any](md toml.MetaData, given []toml.Primitive, def []T) ([]T, error) {
	out := append([]T(nil), def...)
	for i, p := range given {
		var e T
		if i < len(out) {
			e = out[i]
		}
		if err := md.PrimitiveDecode(p, &e); err != nil {
			return nil, err
		}
		if i < len(out) {
			out[i] = e
		} else {
			out = append(out, e)
		}
	}
	return out, nil
}
