package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSaveValidate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "shed", "config.toml")
	c, err := Load(p)
	if err != nil || c != (Config{}) {
		t.Fatalf("missing file: %+v %v", c, err)
	}
	on, n := true, 2
	want := Config{Theme: "night", Metronome: &on, CountIn: &n, Quantize: "1/8", SampleRate: 44100}
	if err := Save(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || got.Theme != "night" || !*got.Metronome || *got.CountIn != 2 || got.Quantize != "1/8" || got.SampleRate != 44100 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{"thme = 'x'", "count_in = 9", "quantize = '1/3'", "sample_rate = 96000"} {
		os.WriteFile(p, []byte(bad), 0o644)
		if _, err := Load(p); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// Every documented option must parse.
	var lines []string
	for _, l := range strings.Split(Example, "\n") {
		if l = strings.TrimPrefix(l, "# "); l != "" {
			lines = append(lines, l)
		}
	}
	os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644)
	if _, err := Load(p); err != nil {
		t.Fatalf("example: %v", err)
	}
}
