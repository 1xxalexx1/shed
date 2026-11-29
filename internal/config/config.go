// Package config reads and writes the user's shed settings file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is ~/.config/shed/config.toml. Zero values mean "default".
type Config struct {
	Theme        string `toml:"theme"`         // workshop, night, paper, moss
	Metronome    *bool  `toml:"metronome"`     // click while recording and playing
	CountIn      *int   `toml:"count_in"`      // bars before recording, 0-4
	Quantize     string `toml:"quantize"`      // off, 1/4, 1/8, 1/16, 1/32
	Mouse        *bool  `toml:"mouse"`         // mouse clicks and scrolling
	SampleRate   int    `toml:"sample_rate"`   // 44100 or 48000
	BufferFrames int    `toml:"buffer_frames"` // audio period; lower is snappier, higher is safer
	// KeyRepeatDelay is the OS "delay until repeat" in ms, so musical
	// typing can tell held keys from taps. Default 500.
	KeyRepeatDelay *int `toml:"key_repeat_delay_ms"`
}

// Path is where the config lives: $SHED_CONFIG, else the OS config dir.
func Path() string {
	if p := os.Getenv("SHED_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "shed", "config.toml")
}

// Load reads the config. A missing file is not an error.
func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	md, err := toml.Decode(string(b), &c)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if und := md.Undecoded(); len(und) > 0 {
		return Config{}, fmt.Errorf("%s: unknown keys %v (run 'shed config' to see the options)", path, und)
	}
	return c, c.Validate()
}

// Validate checks the values that have a fixed set.
func (c Config) Validate() error {
	if c.CountIn != nil && (*c.CountIn < 0 || *c.CountIn > 4) {
		return fmt.Errorf("config: count_in must be 0-4")
	}
	switch c.Quantize {
	case "", "off", "1/4", "1/8", "1/16", "1/32":
	default:
		return fmt.Errorf("config: quantize must be off, 1/4, 1/8, 1/16 or 1/32")
	}
	if c.SampleRate != 0 && c.SampleRate != 44100 && c.SampleRate != 48000 {
		return fmt.Errorf("config: sample_rate must be 44100 or 48000")
	}
	if c.KeyRepeatDelay != nil && (*c.KeyRepeatDelay < 100 || *c.KeyRepeatDelay > 2000) {
		return fmt.Errorf("config: key_repeat_delay_ms must be 100-2000")
	}
	if c.BufferFrames != 0 && (c.BufferFrames < 32 || c.BufferFrames > 4096) {
		return fmt.Errorf("config: buffer_frames must be 32-4096")
	}
	return nil
}

// Save writes the config, creating its directory.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString("# shed settings. 'shed config' lists every option.\n")
	if err := toml.NewEncoder(&b).Encode(c); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Example is the documented config printed by 'shed config'.
const Example = `# theme = "workshop"     # workshop, night, paper (light terminals), moss
# metronome = false      # click on while playing and recording
# count_in = 1           # bars before recording starts, 0-4
# quantize = "1/16"      # recording quantize: off, 1/4, 1/8, 1/16, 1/32
# mouse = true           # clicks and scrolling; off lets the terminal select text
# sample_rate = 48000    # 44100 or 48000
# buffer_frames = 256    # audio period: lower is snappier, raise it if you hear crackles
# key_repeat_delay_ms = 500  # your OS "delay until repeat": lets musical typing tell a held key from taps
`
