// Package fx holds the built-in insert effects. Every effect is stereo,
// processes in place, and never allocates after construction.
package fx

import (
	"fmt"
	"math"
	"sort"
	"strconv"
)

// Effect is a stereo insert.
type Effect interface {
	// Process transforms l and r in place.
	Process(l, r []float32)
	// SetParams applies values in Spec.Params order. Must not allocate.
	SetParams(v []float64)
	// SetTempo tells tempo-synced effects the song tempo.
	SetTempo(bpm float64)
	Reset()
	// Kind is the Spec.Type this effect was built from.
	Kind() string
}

// Param describes one control.
type Param struct {
	Name    string // file key
	Label   string
	Unit    string
	Min     float64
	Max     float64
	Default float64
	Step    float64
	Choices []string // for enum params: value is the index
}

// Format renders v for display.
func (p Param) Format(v float64) string {
	if len(p.Choices) > 0 {
		i := int(v + 0.5)
		if i >= 0 && i < len(p.Choices) {
			return p.Choices[i]
		}
	}
	s := strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
	if p.Step >= 1 {
		s = fmt.Sprintf("%.0f", v)
	}
	if p.Unit != "" {
		s += " " + p.Unit
	}
	return s
}

// Clamp limits v to the param range and snaps enum params.
func (p Param) Clamp(v float64) float64 {
	if v < p.Min {
		v = p.Min
	}
	if v > p.Max {
		v = p.Max
	}
	if len(p.Choices) > 0 {
		v = float64(int(v + 0.5))
	}
	return v
}

// Spec describes an effect type.
type Spec struct {
	Type   string
	Label  string
	Params []Param
	New    func(sr float64) Effect
}

var registry = map[string]*Spec{}

func register(s *Spec) { registry[s.Type] = s }

// Lookup returns the spec for an effect type.
func Lookup(typ string) (*Spec, bool) {
	s, ok := registry[typ]
	return s, ok
}

// Types lists effect types in a stable order.
func Types() []string {
	order := []string{"eq3", "comp", "drive", "filter", "delay", "reverb", "chorus"}
	out := make([]string, 0, len(registry))
	seen := map[string]bool{}
	for _, t := range order {
		if _, ok := registry[t]; ok {
			out = append(out, t)
			seen[t] = true
		}
	}
	var rest []string
	for t := range registry {
		if !seen[t] {
			rest = append(rest, t)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// Defaults returns the default values for a spec.
func (s *Spec) Defaults() []float64 {
	v := make([]float64, len(s.Params))
	for i, p := range s.Params {
		v[i] = p.Default
	}
	return v
}

// Build creates an effect with values (nil = defaults) at sample rate sr.
func (s *Spec) Build(sr, bpm float64, values []float64) Effect {
	if values == nil {
		values = s.Defaults()
	}
	e := s.New(sr)
	e.SetTempo(bpm)
	e.SetParams(values)
	return e
}

// MaxInserts is the per-channel effect slot count.
const MaxInserts = 4
