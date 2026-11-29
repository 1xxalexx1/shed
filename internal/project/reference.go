package project

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"github.com/1xxalexx1/shed/internal/fx"
	"github.com/1xxalexx1/shed/internal/inst"
	"github.com/1xxalexx1/shed/internal/seq"
)

// keyRange is one instrument key as it appears in project.toml, with the
// values the instrument panel allows. It is found by moving each panel
// control to its ends and seeing which key changes, so it can't drift from
// the code.
type keyRange struct {
	Key      string // e.g. "cutoff_hz", "osc[0].table", "kick.decay"
	Label    string
	Min, Max float64
	Default  any
	Choices  []string // string keys: every allowed value
}

// instKinds maps an instrument name to the track kind that makes it.
var instKinds = []struct{ inst, kind string }{
	{"pluck", "pluck"}, {"pad", "pad"}, {"fm", "fm"}, {"wave", "wave"}, {"kit", "drums"}, {"sampler", "sampler"},
}

var (
	rangesOnce sync.Once
	ranges     map[string][]keyRange
)

// instBlock returns the instrument block of t as a flat key → value map.
func instBlock(t *Track) map[string]any {
	var b bytes.Buffer
	var v any
	switch t.Inst {
	case "pluck":
		v = t.Pluck
	case "pad":
		v = t.Pad
	case "fm":
		v = t.FM
	case "wave":
		v = t.Wave
	case "kit":
		v = t.Kit
	case "sampler":
		v = t.Sampler
	}
	if v == nil || reflect.ValueOf(v).IsNil() {
		return nil
	}
	toml.NewEncoder(&b).Encode(v)
	var m map[string]any
	toml.Decode(b.String(), &m)
	out := map[string]any{}
	flatten("", m, out)
	return out
}

func flatten(prefix string, v any, out map[string]any) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if prefix != "" {
				k = prefix + "." + k
			}
			flatten(k, e, out)
		}
	case []map[string]any:
		for i, e := range x {
			flatten(fmt.Sprintf("%s[%d]", prefix, i), e, out)
		}
	case []any:
		for i, e := range x {
			flatten(fmt.Sprintf("%s[%d]", prefix, i), e, out)
		}
	default:
		out[prefix] = v
	}
}

func instRanges() map[string][]keyRange {
	rangesOnce.Do(func() {
		ranges = map[string][]keyRange{}
		for _, ik := range instKinds {
			base, _ := NewTrack(ik.kind, "x")
			def := instBlock(&base)
			for i, p := range base.Params() {
				at := func(v float64) map[string]any {
					t, _ := NewTrack(ik.kind, "x")
					t.Params()[i].Set(v)
					return instBlock(&t)
				}
				lo, hi := at(p.Min), at(p.Max)
				for k := range def {
					if reflect.DeepEqual(lo[k], hi[k]) {
						continue
					}
					r := keyRange{Key: k, Label: p.Group + " " + p.Label, Default: def[k]}
					if _, ok := def[k].(string); ok {
						seen := map[string]bool{}
						for v := p.Min; v <= p.Max; v += math.Max(p.Step, 1) {
							if s, ok := at(v)[k].(string); ok && !seen[s] {
								seen[s] = true
								r.Choices = append(r.Choices, s)
							}
						}
					} else {
						r.Min, r.Max = anyNum(lo[k]), anyNum(hi[k])
						if r.Min > r.Max {
							r.Min, r.Max = r.Max, r.Min
						}
					}
					ranges[ik.inst] = append(ranges[ik.inst], r)
				}
			}
		}
	})
	return ranges
}

func anyNum(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

// RangeWarnings lists instrument values outside what the panel allows.
// They still load; the instrument clamps or misbehaves.
func (p *Project) RangeWarnings() []string {
	var out []string
	rs := instRanges()
	for _, t := range p.Tracks {
		blk := instBlock(&t)
		for _, r := range rs[t.Inst] {
			v, ok := blk[r.Key]
			if !ok {
				continue
			}
			if s, isStr := v.(string); isStr {
				if len(r.Choices) > 0 && !contains(r.Choices, s) {
					out = append(out, fmt.Sprintf("track %q: %s.%s = %q, expected one of %s", t.Name, t.Inst, r.Key, s, strings.Join(r.Choices, ", ")))
				}
				continue
			}
			if _, isBool := v.(bool); isBool {
				continue
			}
			if x := anyNum(v); x < r.Min-1e-9 || x > r.Max+1e-9 {
				out = append(out, fmt.Sprintf("track %q: %s.%s = %v is outside %v to %v", t.Name, t.Inst, r.Key, x, fmtNum(r.Min), fmtNum(r.Max)))
			}
		}
	}
	return out
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

// Reference is the file-format reference printed by 'shed format',
// generated from the code so it is always current.
func Reference() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w("# shed project format (format_version %d)\n\n", FormatVersion)
	w("A project is a directory NAME.shed/ holding project.toml, patterns/NAME.toml\n")
	w("(one per pattern), and samples/ (WAVs). Everything is TOML. Unknown keys are\n")
	w("errors; omitted keys take the defaults below.\n\n")
	w("## Time\n\n")
	w("Positions and lengths are ticks: %d per quarter note. In 4/4 a bar is %d,\n", seq.PPQ, seq.PPQ*4)
	w("a 1/8 is %d, a 1/16 is %d, a 1/8 triplet is %d. Clip start/length/offset and\n", seq.PPQ/2, seq.PPQ/4, seq.PPQ/3)
	w("loop start/end are song ticks; note ticks are relative to the pattern start.\n\n")
	w("## Notes\n\n")
	w("pitch is a name (C4 = MIDI 60, sharps '#', flats 'b': \"F#2\", \"Bb3\") or a MIDI\n")
	w("number. vel is 1-127 (default 100). len > 0. 0 <= tick < pattern length.\n")
	w("A note is cut off at the pattern end. A clip longer than its pattern loops it;\n")
	w("a shorter one plays only the start.\n\n")
	w("Drum kit notes:\n")
	for _, pi := range inst.PieceInfo {
		w("  %-8s %-4s (%d)\n", pi.Name, NoteName(pi.Note), pi.Note)
	}
	w("\n## project.toml top level\n\n")
	w("  format_version = %d      required\n", FormatVersion)
	w("  name = \"song\"\n  bpm = 120                 20-400 (default 120)\n")
	w("  time_signature = [4, 4]  n/4 only (default [4, 4])\n  key = \"A min\"             informational\n")
	w("  master_db = 0.0\n  master_effects = [...]    same form as track effects\n")
	w("  [loop] enabled = true, start = 0, end = %d\n", seq.PPQ*16)
	w("  [[markers]] tick = 0, name = \"intro\"   optional section names on the ruler (1-%d chars)\n\n", maxMarkerName)
	w("## [[tracks]]\n\n")
	w("  name = \"Bass\"\n  instrument = \"pluck\"     pluck | pad | fm | wave | kit | sampler | none\n")
	w("  type = \"synth\"           optional: synth | drums | sampler | audio (inferred)\n")
	w("  preset = \"Sub bass\"      optional starting point; the block below overrides it\n")
	w("  volume_db = 0.0   pan = 0.0 (-1 left .. 1 right)   mute = false   solo = false\n")
	w("  [tracks.<instrument>]     optional; give only the keys you change\n")
	w("  [[tracks.effects]] type = \"reverb\", params = { mix = 0.3 }   (max %d)\n", fx.MaxInserts)
	w("  [[tracks.clips]] start, length, offset (optional), pattern = \"name\"\n")
	w("                   audio tracks: audio = \"samples/take.wav\" instead of pattern\n")
	w("  [[tracks.automation]] param = \"volume\", points = [{ tick = 0, value = -12.0 }, ...]\n")
	w("                   ticks strictly increasing; linear between points, held outside them\n")
	for _, a := range AutoParams {
		desc := map[string]string{"volume": "dB added to the track's volume_db", "pan": "replaces pan while set"}[a.Name]
		w("                   %-7s %s .. %s %s  (%s)\n", a.Name, fmtNum(a.Min), fmtNum(a.Max), a.Unit, desc)
	}
	w("\n")
	rs := instRanges()
	for _, ik := range instKinds {
		w("## Instrument %s\n\n", ik.inst)
		if pr := Presets(ik.inst); len(pr) > 0 {
			var names []string
			for _, p := range pr {
				names = append(names, p.Name)
			}
			w("Presets: %s\n\n", strings.Join(names, ", "))
		}
		w("  %-24s %-14s %s\n", "key", "default", "range")
		for _, r := range rs[ik.inst] {
			if strings.HasPrefix(r.Key, "mod[") {
				continue // the matrix is described below
			}
			rng := fmtNum(r.Min) + " .. " + fmtNum(r.Max)
			switch {
			case r.Key == "root":
				rng = "note name, C-1 .. G9"
			case r.Choices != nil:
				rng = strings.Join(r.Choices, " | ")
			}
			if _, ok := r.Default.(bool); ok {
				rng = "true | false"
			}
			def := fmt.Sprint(r.Default)
			if s, ok := r.Default.(string); ok {
				def = strconv.Quote(s)
			}
			w("  %-24s %-14s %s\n", r.Key, def, rng)
		}
		if ik.inst == "wave" {
			w("\n  osc[0], osc[1] are the two oscillators, env[0] is the amp envelope,\n")
			w("  env[1], env[2] and lfo[0], lfo[1] are free for the mod matrix. In TOML:\n")
			w("  [[tracks.wave.osc]] ... twice, [[tracks.wave.mod]] source/dest/amount.\n")
			w("  Array entries merge by position: the first [[tracks.wave.osc]] edits osc 1\n")
			w("  and only the keys it gives; leave out entries you don't change.\n")
			w("  mod source: %s\n", strings.Join(inst.ModSourceNames, " | "))
			w("  mod dest:   %s\n", strings.Join(inst.ModDestNames, " | "))
			w("  mod amount: -1 .. 1\n")
			w("  default matrix: env2 -> cutoff 0.5, lfo1 -> osc1 pos 0.15, velocity -> cutoff 0.2\n")
		}
		if ik.inst == "sampler" {
			w("\n  file is relative to the project directory, e.g. \"samples/vox.wav\".\n")
		}
		w("\n")
	}
	w("## Effects\n\n")
	for _, typ := range fx.Types() {
		spec, _ := fx.Lookup(typ)
		w("%s:\n", typ)
		for _, p := range spec.Params {
			extra := ""
			if len(p.Choices) > 0 {
				var cs []string
				for i, c := range p.Choices {
					cs = append(cs, fmt.Sprintf("%d=%s", i, c))
				}
				extra = "  (" + strings.Join(cs, ", ") + ")"
			}
			w("  %-12s default %-8s %s .. %s %s%s\n", p.Name, fmtNum(p.Default), fmtNum(p.Min), fmtNum(p.Max), p.Unit, extra)
		}
		w("\n")
	}
	w("## patterns/NAME.toml\n\n")
	w("  format_version = %d\n  name = \"NAME\"            must match the file name ([A-Za-z0-9_-])\n", FormatVersion)
	w("  length = %d             ticks\n  swing = 0.0               0-1, delays every second 1/16\n", seq.PPQ*4)
	w("  notes = [\n    { tick = 0, len = %d, pitch = \"A2\", vel = 100 },\n  ]\n", seq.PPQ/2)
	return b.String()
}

// Check returns everything worth fixing in a project that loaded: values
// out of range, unused patterns, overlapping clips, missing samples.
func (p *Project) Check() []string {
	out := append([]string(nil), p.Warnings...)
	out = append(out, p.RangeWarnings()...)
	used := map[string]bool{}
	for _, t := range p.Tracks {
		for i, c := range t.Clips {
			used[c.Pattern] = true
			for _, d := range t.Clips[i+1:] {
				if c.Start < d.Start+d.Length && d.Start < c.Start+c.Length {
					out = append(out, fmt.Sprintf("track %q: clips at %d and %d overlap (both play)", t.Name, c.Start, d.Start))
				}
			}
			if c.Pattern != "" && p.Patterns[c.Pattern] != nil && c.Offset >= p.Patterns[c.Pattern].Len {
				out = append(out, fmt.Sprintf("track %q: clip at %d has offset %d past its pattern's length", t.Name, c.Start, c.Offset))
			}
		}
		if t.Inst == "kit" {
			for _, c := range t.Clips {
				if pat := p.Patterns[c.Pattern]; pat != nil {
					for _, n := range pat.Notes {
						known := false
						for _, pi := range inst.PieceInfo {
							known = known || pi.Note == n.Pitch
						}
						if !known {
							out = append(out, fmt.Sprintf("pattern %q on drum track %q: %s is not a drum (kit uses C2 D2 D#2 F#2 A#2 A2 D3)", c.Pattern, t.Name, NoteName(n.Pitch)))
							break
						}
					}
				}
			}
		}
	}
	var names []string
	for n := range p.Patterns {
		if !used[n] {
			names = append(names, n)
		}
	}
	if len(names) > 0 {
		out = append(out, "patterns not used by any clip: "+strings.Join(names, ", "))
	}
	return out
}
