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

func TestAutomationInFile(t *testing.T) {
	dir := writeProject(t, `format_version = 1
name = "auto"
[[tracks]]
name = "Pad"
instrument = "pad"
[[tracks.automation]]
param = "volume"
points = [{ tick = 0, value = -24.0 }, { tick = 3840, value = 0.0 }]
[[tracks.clips]]
start = 0
length = 3840
pattern = "a"
`, map[string]string{"a": handPat})
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.BuildSong(48000)
	if err != nil || len(s.Tracks[0].VolAuto) != 2 {
		t.Fatalf("%v %+v", err, s.Tracks[0].VolAuto)
	}
	for _, bad := range []string{
		"[[tracks.automation]]\nparam = \"cutoff\"\npoints = []\n",
		"[[tracks.automation]]\nparam = \"pan\"\npoints = [{ tick = 10, value = 0.0 }, { tick = 5, value = 0.0 }]\n",
		"[[tracks.automation]]\nparam = \"pan\"\npoints = [{ tick = 0, value = 3.0 }]\n",
	} {
		_, err := Load(writeProject(t, "format_version = 1\nname = \"x\"\n[[tracks]]\nname = \"P\"\ninstrument = \"pad\"\n"+bad, nil))
		if err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestWaveArraysOverlayByPosition(t *testing.T) {
	dir := writeProject(t, `format_version = 1
name = "w"
[[tracks]]
name = "Lead"
instrument = "wave"
preset = "Supersaw"
[[tracks.wave.osc]]
table = "vowel"
[[tracks.wave.mod]]
source = "lfo2"
dest = "pan"
amount = 0.5
`, nil)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := p.Tracks[0].Wave
	ref, _ := NewTrack("wave", "x")
	ref.applyPreset("Supersaw")
	sw := ref.Wave
	if w.Osc[0].Table != "vowel" || w.Osc[0].Unison != sw.Osc[0].Unison || w.Osc[0].Level != sw.Osc[0].Level {
		t.Fatalf("osc 1 %+v, preset %+v", w.Osc[0], sw.Osc[0])
	}
	if w.Osc[1] != sw.Osc[1] || len(w.Env) != 3 || w.Env[0] != sw.Env[0] {
		t.Fatalf("untouched entries changed: %+v", w)
	}
	if w.Mod[0].Source != "lfo2" || w.Mod[0].Dest != "pan" || len(w.Mod) != 8 || w.Mod[1] != sw.Mod[1] {
		t.Fatalf("mod %+v", w.Mod)
	}
}

func TestMarkersInFile(t *testing.T) {
	dir := writeProject(t, `format_version = 1
name = "m"
[[markers]]
tick = 7680
name = "drop"
[[markers]]
tick = 0
name = "intro"
`, nil)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Markers) != 2 || p.Markers[0].Name != "intro" {
		t.Fatalf("%+v", p.Markers)
	}
	bad := writeProject(t, "format_version = 1\nname = \"m\"\n[[markers]]\ntick = -1\nname = \"x\"\n", nil)
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "marker") {
		t.Fatalf("err %v", err)
	}
}

func TestSaveKeepsFileMode(t *testing.T) {
	dir := writeProject(t, "format_version = 1\nname = \"m\"\n", nil)
	path := filepath.Join(dir, "project.toml")
	if err := os.Chmod(path, 0o664); err != nil {
		t.Fatal(err)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o664 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
}

func TestSamplePathsMustStayInTheProject(t *testing.T) {
	for _, bad := range []string{"../../etc/passwd", "/etc/passwd", "samples/../../x.wav"} {
		dir := writeProject(t, `format_version = 1
name = "s"
[[tracks]]
name = "S"
instrument = "sampler"
[tracks.sampler]
file = "`+bad+`"
`, nil)
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "inside the project") {
			t.Errorf("%s: err %v", bad, err)
		}
	}
}
