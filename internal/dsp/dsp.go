// Package dsp holds pure, allocation-free signal processing building blocks.
// Nothing here touches I/O, goroutines, or cgo.
package dsp

import "math"

// MidiToFreq converts a MIDI note number (69 = A4) to Hz.
func MidiToFreq(note float64) float64 {
	return 440 * math.Pow(2, (note-69)/12)
}

// DbToGain converts decibels to a linear amplitude factor.
func DbToGain(db float64) float64 {
	return math.Pow(10, db/20)
}

// GainToDb converts a linear amplitude factor to decibels. Zero maps to -Inf.
func GainToDb(g float64) float64 {
	return 20 * math.Log10(g)
}

// PanGains returns equal-power left/right gains for pan in [-1, 1].
func PanGains(pan float64) (l, r float64) {
	if pan < -1 {
		pan = -1
	} else if pan > 1 {
		pan = 1
	}
	a := (pan + 1) * math.Pi / 4
	return math.Cos(a), math.Sin(a)
}
