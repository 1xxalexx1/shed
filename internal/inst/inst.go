// Package inst holds the built-in instruments.
package inst

// Instrument is a polyphonic sound generator driven by note events.
// Implementations must not allocate in Render or the note methods.
type Instrument interface {
	NoteOn(pitch, vel int)
	NoteOff(pitch int)
	// AllOff releases every voice (transport stop).
	AllOff()
	// Render adds len(l) frames into l and r.
	Render(l, r []float32)
}

// MaxVoices is the per-instrument polyphony.
const MaxVoices = 16

// ApplyParams sets a live instrument's parameters from a runtime params
// struct of the matching type. Safe on the audio thread: it only copies.
// Mismatched types are ignored.
func ApplyParams(in Instrument, p any) {
	switch in := in.(type) {
	case *Pluck:
		if v, ok := p.(PluckParams); ok {
			in.P = v
		}
	case *Pad:
		if v, ok := p.(PadParams); ok {
			in.P = v
		}
	case *FM:
		if v, ok := p.(FMParams); ok {
			in.P = v
		}
	case *Kit:
		if v, ok := p.(KitParams); ok {
			in.P = v
		}
	case *Wave:
		if v, ok := p.(WaveParams); ok {
			in.P = v
		}
	case *Sampler:
		if v, ok := p.(SamplerParams); ok {
			in.P = v
		}
	}
}

// None is the silent instrument of audio tracks.
type None struct{}

func (None) NoteOn(pitch, vel int) {}
func (None) NoteOff(pitch int)     {}
func (None) AllOff()               {}
func (None) Render(l, r []float32) {}
