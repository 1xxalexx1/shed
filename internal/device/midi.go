package device

import (
	"io"
)

// MIDIKind is the kind of a decoded MIDI message.
type MIDIKind uint8

const (
	MIDINoteOn MIDIKind = iota + 1
	MIDINoteOff
	MIDISustain // Value >= 64 is down
	MIDICC      // other controllers: Data is the controller number
)

// MIDIMsg is one decoded channel message.
type MIDIMsg struct {
	Kind    MIDIKind
	Channel uint8
	Data    uint8 // note number or controller number
	Value   uint8 // velocity or controller value
	Port    string
}

// MIDIParser decodes a raw MIDI byte stream: running status, note-on with
// velocity 0 as note-off, real-time bytes interleaved anywhere, SysEx
// skipped.
type MIDIParser struct {
	status uint8
	buf    [2]byte
	n      int
	sysex  bool
}

// Feed decodes b and calls emit for each complete note or controller
// message. Other messages (pitch bend, aftertouch, program change, clock)
// are parsed and dropped.
func (p *MIDIParser) Feed(b []byte, emit func(MIDIMsg)) {
	for _, c := range b {
		switch {
		case c >= 0xF8: // real-time: never interrupts running status
			continue
		case c == 0xF0:
			p.sysex, p.status = true, 0
			continue
		case c == 0xF7:
			p.sysex = false
			continue
		case c >= 0xF0: // other system common: clears running status
			p.sysex, p.status, p.n = false, 0, 0
			continue
		case c >= 0x80:
			p.sysex, p.status, p.n = false, c, 0
			continue
		}
		if p.sysex || p.status == 0 {
			continue
		}
		p.buf[p.n] = c
		p.n++
		kind := p.status & 0xF0
		need := 2
		if kind == 0xC0 || kind == 0xD0 {
			need = 1
		}
		if p.n < need {
			continue
		}
		p.n = 0
		ch := p.status & 0x0F
		switch kind {
		case 0x90:
			if p.buf[1] == 0 {
				emit(MIDIMsg{Kind: MIDINoteOff, Channel: ch, Data: p.buf[0]})
			} else {
				emit(MIDIMsg{Kind: MIDINoteOn, Channel: ch, Data: p.buf[0], Value: p.buf[1]})
			}
		case 0x80:
			emit(MIDIMsg{Kind: MIDINoteOff, Channel: ch, Data: p.buf[0], Value: p.buf[1]})
		case 0xB0:
			k := MIDICC
			if p.buf[0] == 64 {
				k = MIDISustain
			}
			emit(MIDIMsg{Kind: k, Channel: ch, Data: p.buf[0], Value: p.buf[1]})
		}
	}
}

// MIDIInput is an open MIDI input port.
type MIDIInput struct {
	Name string
	rc   io.ReadCloser
}

// Close stops reading.
func (in *MIDIInput) Close() error { return in.rc.Close() }

// run reads the port until it errors (unplugged or closed), sending decoded
// messages to out.
func (in *MIDIInput) run(out chan<- MIDIMsg) {
	var p MIDIParser
	buf := make([]byte, 256)
	for {
		n, err := in.rc.Read(buf)
		p.Feed(buf[:n], func(m MIDIMsg) {
			m.Port = in.Name
			select {
			case out <- m:
			default: // UI is not keeping up: drop rather than block
			}
		})
		if err != nil {
			return
		}
	}
}

// Listen starts reading in, sending messages to out.
func (in *MIDIInput) Listen(out chan<- MIDIMsg) { go in.run(out) }
