package wav

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestEncoderHeaderAndSamples(t *testing.T) {
	for _, tc := range []struct {
		f    Format
		bits int
	}{{PCM16, 16}, {PCM24, 24}, {Float32, 32}} {
		p := filepath.Join(t.TempDir(), "x.wav")
		fh, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		e, err := NewEncoder(fh, 48000, tc.f)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Write([]float32{0, 1, -1, 2}, []float32{0.5, -0.5, 0, -2}); err != nil {
			t.Fatal(err)
		}
		if err := e.Close(); err != nil {
			t.Fatal(err)
		}
		fh.Close()
		b, _ := os.ReadFile(p)
		bps := tc.bits / 8
		if len(b) != 44+4*2*bps {
			t.Fatalf("%v: size %d", tc.f, len(b))
		}
		if string(b[0:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
			t.Fatalf("%v: bad chunk ids", tc.f)
		}
		if got := binary.LittleEndian.Uint32(b[40:]); got != uint32(4*2*bps) {
			t.Fatalf("%v: data len %d", tc.f, got)
		}
		if got := binary.LittleEndian.Uint16(b[34:]); int(got) != tc.bits {
			t.Fatalf("%v: bits %d", tc.f, got)
		}
		if tc.f == PCM16 {
			// frame 1 left = 1.0 -> 32767; frame 3 left = 2.0 clamps
			if v := int16(binary.LittleEndian.Uint16(b[44+4:])); v != 32767 {
				t.Fatalf("full scale = %d", v)
			}
			if v := int16(binary.LittleEndian.Uint16(b[44+14:])); v != -32767 {
				t.Fatalf("clamped = %d", v)
			}
		}
	}
}
