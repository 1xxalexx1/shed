package project

import (
	"fmt"
	"sort"
	"strings"
)

// Marker names a point in the song ("verse", "drop") on the ruler.
type Marker struct {
	Tick int64  `toml:"tick"`
	Name string `toml:"name"`
}

const maxMarkerName = 24

// SetMarker adds a marker at tick, or renames the one already there.
func (p *Project) SetMarker(tick int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxMarkerName {
		return fmt.Errorf("marker names are 1-%d characters", maxMarkerName)
	}
	for i := range p.Markers {
		if p.Markers[i].Tick == tick {
			p.Markers[i].Name = name
			return nil
		}
	}
	p.Markers = append(p.Markers, Marker{Tick: tick, Name: name})
	sort.Slice(p.Markers, func(i, j int) bool { return p.Markers[i].Tick < p.Markers[j].Tick })
	return nil
}

// DeleteMarker removes the marker at tick and reports whether one was there.
func (p *Project) DeleteMarker(tick int64) bool {
	for i, mk := range p.Markers {
		if mk.Tick == tick {
			p.Markers = append(p.Markers[:i], p.Markers[i+1:]...)
			return true
		}
	}
	return false
}

// NextMarker is the first marker after tick (dir 1) or before it (dir -1).
func (p *Project) NextMarker(tick int64, dir int) (Marker, bool) {
	if dir > 0 {
		for _, mk := range p.Markers {
			if mk.Tick > tick {
				return mk, true
			}
		}
		return Marker{}, false
	}
	for i := len(p.Markers) - 1; i >= 0; i-- {
		if p.Markers[i].Tick < tick {
			return p.Markers[i], true
		}
	}
	return Marker{}, false
}

func (p *Project) validateMarkers() error {
	for i, mk := range p.Markers {
		if mk.Tick < 0 {
			return fmt.Errorf("marker %d %q: tick must be 0 or more", i+1, mk.Name)
		}
		if n := len([]rune(strings.TrimSpace(mk.Name))); n == 0 || n > maxMarkerName {
			return fmt.Errorf("marker %d: name must be 1-%d characters", i+1, maxMarkerName)
		}
		if i > 0 && p.Markers[i-1].Tick >= mk.Tick {
			return fmt.Errorf("marker %d %q: markers must have increasing ticks", i+1, mk.Name)
		}
	}
	return nil
}

func (p *Project) markerAt(tick int64) (Marker, bool) {
	for _, mk := range p.Markers {
		if mk.Tick == tick {
			return mk, true
		}
	}
	return Marker{}, false
}
