package project

import (
	"fmt"
	"sort"
	"strings"

	"github.com/1xxalexx1/shed/internal/fx"
)

// Effect is one insert on disk.
type Effect struct {
	Type   string             `toml:"type"`
	Params map[string]float64 `toml:"params"`
}

// NewEffect returns an effect of typ with default params.
func NewEffect(typ string) (Effect, error) {
	spec, ok := fx.Lookup(typ)
	if !ok {
		return Effect{}, fmt.Errorf("unknown effect %q (have %s)", typ, strings.Join(fx.Types(), ", "))
	}
	e := Effect{Type: typ, Params: map[string]float64{}}
	for _, p := range spec.Params {
		e.Params[p.Name] = p.Default
	}
	return e, nil
}

// Values returns params in spec order, defaulting any that are missing.
func (e Effect) Values() ([]float64, *fx.Spec, error) {
	spec, ok := fx.Lookup(e.Type)
	if !ok {
		return nil, nil, fmt.Errorf("unknown effect %q (have %s)", e.Type, strings.Join(fx.Types(), ", "))
	}
	known := map[string]bool{}
	v := make([]float64, len(spec.Params))
	for i, p := range spec.Params {
		known[p.Name] = true
		x, ok := e.Params[p.Name]
		if !ok {
			x = p.Default
		}
		if x < p.Min || x > p.Max {
			return nil, nil, fmt.Errorf("%s %s = %v is out of range %v-%v", e.Type, p.Name, x, p.Min, p.Max)
		}
		v[i] = x
	}
	var unknown []string
	for k := range e.Params {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, nil, fmt.Errorf("%s has unknown params %v", e.Type, unknown)
	}
	return v, spec, nil
}

// Clone copies the effect and its params map.
func (e Effect) Clone() Effect {
	c := Effect{Type: e.Type, Params: make(map[string]float64, len(e.Params))}
	for k, v := range e.Params {
		c.Params[k] = v
	}
	return c
}

func validateEffects(where string, es []Effect) error {
	if len(es) > fx.MaxInserts {
		return fmt.Errorf("%s: %d effects, max %d", where, len(es), fx.MaxInserts)
	}
	for _, e := range es {
		if _, _, err := e.Values(); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
	}
	return nil
}

// BuildEffects creates live effects for an insert chain.
func BuildEffects(es []Effect, sr, bpm float64) ([]fx.Effect, error) {
	out := make([]fx.Effect, 0, len(es))
	for _, e := range es {
		v, spec, err := e.Values()
		if err != nil {
			return nil, err
		}
		out = append(out, spec.Build(sr, bpm, v))
	}
	return out, nil
}
