// Package export renders a song to a WAV file.
package export

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

// StemName makes a file name for track i's stem: "02-bass.wav".
func StemName(i int, track string) string {
	b := make([]rune, 0, len(track))
	for _, r := range strings.ToLower(track) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b = append(b, r)
		case r == ' ' || r == '-' || r == '_':
			if len(b) > 0 && b[len(b)-1] != '-' {
				b = append(b, '-')
			}
		}
	}
	name := strings.Trim(string(b), "-")
	if name == "" {
		name = "track"
	}
	return fmt.Sprintf("%02d-%s.wav", i+1, name)
}

// Stems renders one WAV per track into dir. build must return a fresh song
// each call (instruments and effects carry state). Each stem has only its
// own track audible and bypasses master effects and master volume.
func Stems(dir string, names []string, build func() (*engine.Song, error), o Options) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for i, name := range names {
		song, err := build()
		if err != nil {
			return out, err
		}
		for j, t := range song.Tracks {
			t.Solo = false
			t.Mute = j != i
		}
		song.MasterInserts, song.Master = nil, 1
		path := filepath.Join(dir, StemName(i, name))
		if _, err := WAV(path, song, o); err != nil {
			return out, fmt.Errorf("stem %q: %w", name, err)
		}
		out = append(out, path)
	}
	return out, nil
}
