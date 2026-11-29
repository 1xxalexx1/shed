package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProject(t *testing.T, proj string, pats map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "hand.shed")
	os.MkdirAll(filepath.Join(dir, "patterns"), 0o755)
	os.WriteFile(filepath.Join(dir, "project.toml"), []byte(proj), 0o644)
	for n, s := range pats {
		os.WriteFile(filepath.Join(dir, "patterns", n+".toml"), []byte(s), 0o644)
	}
	return dir
}

const handPat = "format_version = 1\nname = \"a\"\nlength = 3840\nnotes = [ { tick = 0, len = 480, pitch = \"A2\" } ]\n"

func TestHandWrittenMinimal(t *testing.T) {
	dir := writeProject(t, `format_version = 1
name = "hand"

[[tracks]]
name = "Lead"
instrument = "wave"
preset = "supersaw"
[tracks.wave]
cutoff = 0.3
[[tracks.clips]]
start = 0
length = 3840
pattern = "a"

[[tracks]]
name = "Beat"
type = "drums"
[tracks.kit.snare]
level_db = -2.0
`, map[string]string{"a": handPat})
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.BPM != 120 || p.TimeSig != [2]int{4, 4} {
		t.Fatalf("defaults: %v %v", p.BPM, p.TimeSig)
	}
	lead, beat := p.Tracks[0], p.Tracks[1]
	if lead.Type != "synth" || lead.Preset != "Supersaw" || lead.Wave.Cutoff != 0.3 || lead.Wave.Osc[0].Unison < 2 {
		t.Fatalf("lead %+v %+v", lead, lead.Wave)
	}
	if beat.Inst != "kit" || beat.Kit.Snare.LevelDB != -2 || beat.Kit.Snare.Decay == 0 || beat.Kit.Kick.Decay == 0 {
		t.Fatalf("beat kit %+v", beat.Kit)
	}
	if p.Patterns["a"].Notes[0].Vel != 100 {
		t.Fatal("vel default")
	}
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err != nil {
		t.Fatalf("reload: %v", err)
	}
}

func TestHandWrittenErrors(t *testing.T) {
	base := "format_version = 1\nname = \"x\"\n"
	cases := []struct{ proj, pat, want string }{
		{base + "[[tracks]]\nname = \"a\"\ninstrument = \"wave\"\npreset = \"nope\"\n", handPat, "unknown wave preset"},
		{base + "[[tracks]]\nname = \"a\"\n", handPat, "needs an instrument"},
		{base + "[[tracks]]\nname = \"a\"\ninstrument = \"pluck\"\n[tracks.pluck]\ncutof_hz = 3.0\n", handPat, "unknown keys"},
		{base + "tempo = 90\n", handPat, "unknown keys"},
		{base, strings.Replace(handPat, "tick = 0", "tick = 5000", 1), "outside the pattern"},
		{base, strings.Replace(handPat, "pitch = \"A2\"", "pitch = \"A2\", vel = 300", 1), "vel 300"},
	}
	for _, c := range cases {
		_, err := Load(writeProject(t, c.proj, map[string]string{"a": c.pat}))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("want %q, got %v", c.want, err)
		}
	}
}
