package wav

import (
	"bytes"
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

func TestDecodeRoundTrip(t *testing.T) {
	for _, f := range []Format{PCM16, PCM24, Float32} {
		p := filepath.Join(t.TempDir(), "x.wav")
		fh, _ := os.Create(p)
		e, _ := NewEncoder(fh, 44100, f)
		l := []float32{0, 0.5, -0.5, 0.25}
		r := []float32{0.1, -0.1, 0.9, -0.9}
		e.Write(l, r)
		e.Close()
		fh.Close()
		a, err := ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if a.Rate != 44100 || a.Frames() != 4 {
			t.Fatalf("%v: rate %d frames %d", f, a.Rate, a.Frames())
		}
		for i := range l {
			if d := a.L[i] - l[i]; d > 1e-4 || d < -1e-4 {
				t.Fatalf("%v: L[%d] = %v want %v", f, i, a.L[i], l[i])
			}
			if d := a.R[i] - r[i]; d > 1e-4 || d < -1e-4 {
				t.Fatalf("%v: R[%d] = %v want %v", f, i, a.R[i], r[i])
			}
		}
	}
}

// monoWAV builds a mono 8-bit file with a LIST chunk before data.
func monoWAV() []byte {
	var b []byte
	le16 := func(v uint16) { b = binary.LittleEndian.AppendUint16(b, v) }
	le32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	b = append(b, "RIFF"...)
	le32(0)
	b = append(b, "WAVEfmt "...)
	le32(16)
	le16(1)
	le16(1)
	le32(22050)
	le32(22050)
	le16(1)
	le16(8)
	b = append(b, "LIST"...)
	le32(3)
	b = append(b, 'a', 'b', 'c', 0) // odd size + pad byte
	b = append(b, "data"...)
	le32(3)
	b = append(b, 128, 255, 0)
	return b
}

func TestDecodeMono8WithExtraChunk(t *testing.T) {
	a, err := Decode(bytes.NewReader(monoWAV()))
	if err != nil {
		t.Fatal(err)
	}
	if a.Rate != 22050 || a.Frames() != 3 || a.L[0] != 0 || a.L[1] < 0.98 || a.L[2] != -1 {
		t.Fatalf("got %+v", a)
	}
	if &a.L[0] != &a.R[0] {
		t.Fatal("mono should share L and R")
	}
}

func TestDecodeRejectsJunk(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("RIFF\x00\x00\x00\x00JUNK"), []byte("hello world, not audio")} {
		if _, err := Decode(bytes.NewReader(b)); err == nil {
			t.Fatalf("accepted %q", b)
		}
	}
}
