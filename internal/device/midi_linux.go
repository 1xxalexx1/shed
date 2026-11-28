//go:build linux

package device

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OpenMIDIInputs opens every raw MIDI port the kernel exposes
// (/dev/snd/midiC*D*: USB keyboards and interfaces show up here with no
// extra software). A port another program holds open is skipped.
func OpenMIDIInputs() ([]*MIDIInput, []error) {
	paths, _ := filepath.Glob("/dev/snd/midiC*D*")
	var ins []*MIDIInput
	var errs []error
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", portName(p), err))
			continue
		}
		ins = append(ins, &MIDIInput{Name: portName(p), rc: f})
	}
	return ins, errs
}

// portName turns /dev/snd/midiC1D0 into the card's name, e.g. "Keystation".
func portName(path string) string {
	base := filepath.Base(path) // midiC1D0
	var card, dev int
	if _, err := fmt.Sscanf(base, "midiC%dD%d", &card, &dev); err != nil {
		return base
	}
	id, err := os.ReadFile(fmt.Sprintf("/proc/asound/card%d/id", card))
	name := strings.TrimSpace(string(id))
	if err != nil || name == "" {
		name = fmt.Sprintf("card %d", card)
	}
	if dev > 0 {
		name += fmt.Sprintf(" #%d", dev+1)
	}
	return name
}
