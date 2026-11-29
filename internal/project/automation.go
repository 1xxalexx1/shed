package project

import (
	"fmt"
	"sort"

	"github.com/1xxalexx1/shed/internal/engine"
)

// Automation is one parameter's curve over the song.
type Automation struct {
	Param  string   `toml:"param"` // volume (dB on top of the fader) or pan
	Points []AutoPt `toml:"points"`
}

// AutoPt is a breakpoint; values are linear between points.
type AutoPt struct {
	Tick  int64   `toml:"tick"`
	Value float64 `toml:"value"`
}

// AutoParams are the parameters a track can automate, with their ranges.
var AutoParams = []struct {
	Name     string
	Min, Max float64
	Unit     string
}{
	{"volume", -48, 6, "dB"},
	{"pan", -1, 1, ""},
}

// AutoRange returns the range for param, and false if it isn't automatable.
func AutoRange(param string) (lo, hi float64, ok bool) {
	for _, p := range AutoParams {
		if p.Name == param {
			return p.Min, p.Max, true
		}
	}
	return 0, 0, false
}

func validateAutomation(t Track) error {
	seen := map[string]bool{}
	for _, a := range t.Automation {
		lo, hi, ok := AutoRange(a.Param)
		if !ok {
			return fmt.Errorf("track %q: can't automate %q (use volume or pan)", t.Name, a.Param)
		}
		if seen[a.Param] {
			return fmt.Errorf("track %q: two %s automation lanes", t.Name, a.Param)
		}
		seen[a.Param] = true
		for i, p := range a.Points {
			if p.Tick < 0 || (i > 0 && p.Tick <= a.Points[i-1].Tick) {
				return fmt.Errorf("track %q: %s automation points must have increasing ticks >= 0 (point %d at %d)", t.Name, a.Param, i+1, p.Tick)
			}
			if p.Value < lo || p.Value > hi {
				return fmt.Errorf("track %q: %s automation value %v is outside %v to %v", t.Name, a.Param, p.Value, lo, hi)
			}
		}
	}
	return nil
}

// Lane returns the track's automation for param, creating it if asked.
func (t *Track) Lane(param string, create bool) *Automation {
	for i := range t.Automation {
		if t.Automation[i].Param == param {
			return &t.Automation[i]
		}
	}
	if !create {
		return nil
	}
	t.Automation = append(t.Automation, Automation{Param: param})
	return &t.Automation[len(t.Automation)-1]
}

// SetPoint sets the value at tick, adding a point there if needed.
func (a *Automation) SetPoint(tick int64, v float64) {
	i := sort.Search(len(a.Points), func(i int) bool { return a.Points[i].Tick >= tick })
	if i < len(a.Points) && a.Points[i].Tick == tick {
		a.Points[i].Value = v
		return
	}
	a.Points = append(a.Points, AutoPt{})
	copy(a.Points[i+1:], a.Points[i:])
	a.Points[i] = AutoPt{Tick: tick, Value: v}
}

// DeletePoint removes the point at tick and reports whether there was one.
func (a *Automation) DeletePoint(tick int64) bool {
	for i, p := range a.Points {
		if p.Tick == tick {
			a.Points = append(a.Points[:i], a.Points[i+1:]...)
			return true
		}
	}
	return false
}

func (a *Automation) engine() []engine.AutoPoint {
	if a == nil || len(a.Points) == 0 {
		return nil
	}
	out := make([]engine.AutoPoint, len(a.Points))
	for i, p := range a.Points {
		out[i] = engine.AutoPoint{Tick: p.Tick, V: p.Value}
	}
	return out
}

// AutomationOf returns track i's volume and pan curves for the engine.
func (p *Project) AutomationOf(i int) (vol, pan []engine.AutoPoint) {
	t := &p.Tracks[i]
	return t.Lane("volume", false).engine(), t.Lane("pan", false).engine()
}
