package project

import "github.com/1xxalexx1/shed/internal/seq"

// Clone returns a deep copy of the project, sharing nothing mutable.
func (p *Project) Clone() *Project {
	q := *p
	q.MasterEffects = cloneEffects(p.MasterEffects)
	q.Markers = append([]Marker(nil), p.Markers...)
	q.Tracks = make([]Track, len(p.Tracks))
	for i, t := range p.Tracks {
		t.Clips = append([]Clip(nil), t.Clips...)
		t.Effects = cloneEffects(t.Effects)
		if t.Automation != nil {
			auto := make([]Automation, len(t.Automation))
			for j, a := range t.Automation {
				auto[j] = Automation{Param: a.Param, Points: append([]AutoPt(nil), a.Points...)}
			}
			t.Automation = auto
		}
		if t.Pluck != nil {
			v := *t.Pluck
			t.Pluck = &v
		}
		if t.Pad != nil {
			v := *t.Pad
			t.Pad = &v
		}
		if t.FM != nil {
			v := *t.FM
			t.FM = &v
		}
		if t.Wave != nil {
			v := *t.Wave
			v.Osc = append([]WaveOsc(nil), v.Osc...)
			v.Env = append([]WaveEnv(nil), v.Env...)
			v.LFO = append([]WaveLFO(nil), v.LFO...)
			v.Mod = append([]WaveMod(nil), v.Mod...)
			t.Wave = &v
		}
		if t.Sampler != nil {
			v := *t.Sampler
			t.Sampler = &v
		}
		if t.Kit != nil {
			v := *t.Kit
			t.Kit = &v
		}
		q.Tracks[i] = t
	}
	q.Patterns = make(map[string]*seq.Pattern, len(p.Patterns))
	for k, pat := range p.Patterns {
		v := *pat
		v.Notes = append([]seq.Note(nil), pat.Notes...)
		q.Patterns[k] = &v
	}
	return &q
}

func cloneEffects(es []Effect) []Effect {
	if es == nil {
		return nil
	}
	out := make([]Effect, len(es))
	for i, e := range es {
		out[i] = e.Clone()
	}
	return out
}
