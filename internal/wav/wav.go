// Package wav writes RIFF/WAVE files: 16/24-bit PCM and 32-bit float.
package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// Format is a sample encoding.
type Format int

const (
	PCM16 Format = iota
	PCM24
	Float32
)

// ParseFormat maps "16", "24", "32f"/"float" to a Format.
func ParseFormat(s string) (Format, error) {
	switch s {
	case "16":
		return PCM16, nil
	case "24":
		return PCM24, nil
	case "32f", "32", "float":
		return Float32, nil
	}
	return 0, fmt.Errorf("unknown WAV bit depth %q (use 16, 24, or 32f)", s)
}

func (f Format) bytes() int {
	switch f {
	case PCM24:
		return 3
	case Float32:
		return 4
	}
	return 2
}

// Encoder streams stereo frames to a WAV file and fixes up the header on
// Close.
type Encoder struct {
	w      io.WriteSeeker
	format Format
	rate   int
	frames int64
	buf    []byte
	err    error
}

// NewEncoder writes a provisional header and returns a stereo encoder.
func NewEncoder(w io.WriteSeeker, rate int, f Format) (*Encoder, error) {
	e := &Encoder{w: w, format: f, rate: rate}
	if err := e.header(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *Encoder) header() error {
	bps := e.format.bytes()
	dataLen := uint32(e.frames * int64(2*bps))
	var h [44]byte
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], 36+dataLen)
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	tag := uint16(1)
	if e.format == Float32 {
		tag = 3
	}
	binary.LittleEndian.PutUint16(h[20:], tag)
	binary.LittleEndian.PutUint16(h[22:], 2)
	binary.LittleEndian.PutUint32(h[24:], uint32(e.rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(e.rate*2*bps))
	binary.LittleEndian.PutUint16(h[32:], uint16(2*bps))
	binary.LittleEndian.PutUint16(h[34:], uint16(8*bps))
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], dataLen)
	_, err := e.w.Write(h[:])
	return err
}

// Write appends frames from separate left/right buffers of equal length.
func (e *Encoder) Write(l, r []float32) error {
	if e.err != nil {
		return e.err
	}
	if len(l) != len(r) {
		return errors.New("wav: channel length mismatch")
	}
	bps := e.format.bytes()
	need := len(l) * 2 * bps
	if cap(e.buf) < need {
		e.buf = make([]byte, need)
	}
	b := e.buf[:need]
	o := 0
	for i := range l {
		for _, v := range [2]float32{l[i], r[i]} {
			switch e.format {
			case Float32:
				binary.LittleEndian.PutUint32(b[o:], math.Float32bits(v))
			case PCM24:
				s := quant(v, 8388607)
				b[o], b[o+1], b[o+2] = byte(s), byte(s>>8), byte(s>>16)
			default:
				binary.LittleEndian.PutUint16(b[o:], uint16(int16(quant(v, 32767))))
			}
			o += bps
		}
	}
	if _, err := e.w.Write(b); err != nil {
		e.err = err
		return err
	}
	e.frames += int64(len(l))
	return nil
}

// quant clamps to [-1, 1] and scales, rounding to nearest.
func quant(v float32, full float64) int32 {
	x := float64(v)
	if x > 1 {
		x = 1
	} else if x < -1 {
		x = -1
	} else if x != x { // NaN
		x = 0
	}
	return int32(math.Round(x * full))
}

// Frames reports frames written so far.
func (e *Encoder) Frames() int64 { return e.frames }

// Close rewrites the header with final sizes. It does not close the writer.
func (e *Encoder) Close() error {
	if e.err != nil {
		return e.err
	}
	if _, err := e.w.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := e.header(); err != nil {
		return err
	}
	_, err := e.w.Seek(0, io.SeekEnd)
	return err
}
