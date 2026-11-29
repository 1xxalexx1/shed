package ui

import (
	"path/filepath"
	"testing"

	"github.com/1xxalexx1/shed/internal/config"
	"github.com/1xxalexx1/shed/internal/seq"
)

func TestConfigAndTheme(t *testing.T) {
	defer SetTheme("workshop")
	on, n := true, 2
	path := filepath.Join(t.TempDir(), "config.toml")
	m := testModel(t, 120, 36).WithConfig(config.Config{Theme: "paper", Metronome: &on, CountIn: &n, Quantize: "1/8"}, path)
	if themeName != "paper" || !m.rec.metro || m.rec.countBars != 2 || m.rec.quant != seq.PPQ/2 {
		t.Fatalf("theme %s metro %v count %d quant %d", themeName, m.rec.metro, m.rec.countBars, m.rec.quant)
	}
	m, _ = typeCmd(m, "theme moss")
	c, err := config.Load(path)
	if err != nil || c.Theme != "moss" || themeName != "moss" || c.CountIn == nil || *c.CountIn != 2 {
		t.Fatalf("saved %+v %v (%s)", c, err, m.status)
	}
	m, _ = typeCmd(m, "theme nope")
	if themeName != "moss" {
		t.Fatal("bad theme switched")
	}
	for _, name := range ThemeNames() {
		SetTheme(name)
		if v := m.View(); len(v) == 0 {
			t.Fatal("empty view")
		}
	}
}
