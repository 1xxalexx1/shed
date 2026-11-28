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
