//go:build !linux

package device

import "errors"

// OpenMIDIInputs is not implemented on this platform yet.
func OpenMIDIInputs() ([]*MIDIInput, []error) {
	return nil, []error{errors.New("MIDI input is only supported on Linux so far")}
}
