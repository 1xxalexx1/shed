package wav

import (
	"bytes"
	"testing"
)

func FuzzDecode(f *testing.F) {
	// A tiny valid file: 16-bit stereo, two frames.
	hdr := []byte("RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00\x80\xbb\x00\x00\x00\xee\x02\x00\x04\x00\x10\x00data\x08\x00\x00\x00\x00\x10\x00\xf0\xff\x7f\x00\x80")
	f.Add(hdr)
	f.Add([]byte("RIFF\x00\x00\x00\x00WAVE"))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := Decode(bytes.NewReader(b))
		if err != nil {
			return
		}
		if a.Rate <= 0 || len(a.L) != len(a.R) {
			t.Fatalf("rate %d, %d/%d frames", a.Rate, len(a.L), len(a.R))
		}
	})
}
