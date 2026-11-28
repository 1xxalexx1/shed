// Package export renders a song to a WAV file.
package export

import (
	"os"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/wav"
)

// Options for a WAV export.
type Options struct {
	Rate       int
	Format     wav.Format
	Start, End int64   // ticks
	MaxTail    float64 // seconds
}

// WAV renders song into path and returns the length in seconds. The song
// must not be playing in a live engine: build a fresh one for export.
// On failure the partial file is removed.
func WAV(path string, song *engine.Song, o Options) (float64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	enc, err := wav.NewEncoder(f, o.Rate, o.Format)
	if err != nil {
		f.Close()
		os.Remove(path)
		return 0, err
	}
	err = engine.RenderOffline(float64(o.Rate), song, engine.RenderOptions{Start: o.Start, End: o.End, MaxTail: o.MaxTail}, enc.Write)
	if err == nil {
		err = enc.Close()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return 0, err
	}
	return float64(enc.Frames()) / float64(o.Rate), nil
}
