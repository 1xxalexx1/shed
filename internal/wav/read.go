package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// Audio is decoded sample data. Mono files have R == L (same slice).
type Audio struct {
	L, R []float32
	Rate int
}

// Frames is the length in sample frames.
func (a *Audio) Frames() int { return len(a.L) }

// MaxFrames caps decoded length (10 minutes at 48 kHz) so a stray huge
// file can't eat all memory.
const MaxFrames = 48000 * 600

// ReadFile decodes a WAV file.
func ReadFile(path string) (*Audio, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Decode(f)
}

// Decode reads a RIFF/WAVE stream: PCM 8/16/24/32-bit, float 32/64-bit,
// mono or stereo (extra channels are dropped), including WAVE_FORMAT_EXTENSIBLE.
func Decode(r io.Reader) (*Audio, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, fmt.Errorf("not a WAV file: %w", err)
	}
	if string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, errors.New("not a WAV file (missing RIFF/WAVE header)")
	}
	var (
		format, channels, bits uint16
		rate                   uint32
		haveFmt                bool
	)
	for {
		var ch [8]byte
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			return nil, errors.New("WAV file has no data chunk")
		}
		id := string(ch[0:4])
		size := binary.LittleEndian.Uint32(ch[4:])
		switch id {
		case "fmt ":
			if size < 16 || size > 1<<16 {
				return nil, errors.New("bad WAV fmt chunk")
			}
			b := make([]byte, size)
			if _, err := io.ReadFull(r, b); err != nil {
				return nil, err
			}
			format = binary.LittleEndian.Uint16(b[0:])
			channels = binary.LittleEndian.Uint16(b[2:])
			rate = binary.LittleEndian.Uint32(b[4:])
			bits = binary.LittleEndian.Uint16(b[14:])
			if format == 0xFFFE && size >= 26 { // WAVE_FORMAT_EXTENSIBLE: real tag in the sub-format GUID
				format = binary.LittleEndian.Uint16(b[24:])
			}
			haveFmt = true
			if size%2 == 1 {
				io.CopyN(io.Discard, r, 1)
			}
		case "data":
			if !haveFmt {
				return nil, errors.New("WAV data chunk before fmt chunk")
			}
			return decodeData(r, size, format, channels, bits, rate)
		default:
			skip := int64(size) + int64(size%2)
			if _, err := io.CopyN(io.Discard, r, skip); err != nil {
				return nil, errors.New("WAV file has no data chunk")
			}
		}
	}
}

func decodeData(r io.Reader, size uint32, format, channels, bits uint16, rate uint32) (*Audio, error) {
	if channels == 0 || channels > 32 || rate == 0 || rate > 384000 {
		return nil, fmt.Errorf("unsupported WAV: %d channels at %d Hz", channels, rate)
	}
	isFloat := format == 3
	if format != 1 && !isFloat {
		return nil, fmt.Errorf("unsupported WAV encoding (format tag %d); use PCM or float", format)
	}
	bps := int(bits / 8)
	if bits%8 != 0 || bps < 1 || bps > 8 || (isFloat && bps != 4 && bps != 8) || (!isFloat && bps > 4) {
		return nil, fmt.Errorf("unsupported WAV bit depth %d", bits)
	}
	frameBytes := bps * int(channels)
	frames := int(size) / frameBytes
	if size == 0xFFFFFFFF || frames > MaxFrames {
		frames = MaxFrames // streaming writers put a placeholder size; read until EOF
	}
	// Read what is really there (up to the cap) instead of trusting the
	// header's size, which can be a placeholder or a lie.
	data, err := io.ReadAll(io.LimitReader(r, int64(frames)*int64(frameBytes)))
	if err != nil {
		return nil, err
	}
	frames = len(data) / frameBytes
	a := &Audio{L: make([]float32, frames), Rate: int(rate)}
	if channels > 1 {
		a.R = make([]float32, frames)
	} else {
		a.R = a.L
	}
	sample := func(b []byte) float32 {
		switch {
		case isFloat && bps == 4:
			return math.Float32frombits(binary.LittleEndian.Uint32(b))
		case isFloat:
			return float32(math.Float64frombits(binary.LittleEndian.Uint64(b)))
		case bps == 1:
			return (float32(b[0]) - 128) / 128
		case bps == 2:
			return float32(int16(binary.LittleEndian.Uint16(b))) / 32768
		case bps == 3:
			v := int32(b[0]) | int32(b[1])<<8 | int32(int8(b[2]))<<16
			return float32(v) / 8388608
		}
		return float32(int32(binary.LittleEndian.Uint32(b))) / 2147483648
	}
	for i := 0; i < frames; i++ {
		o := i * frameBytes
		a.L[i] = sample(data[o:])
		if channels > 1 {
			a.R[i] = sample(data[o+bps:])
		}
	}
	return a, nil
}
