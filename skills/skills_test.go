package skills

import (
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/project"
)

// The example the skill points at must load cleanly and pass check.
func TestExampleProject(t *testing.T) {
	p, err := project.Load("shed/example.shed")
	if err != nil {
		t.Fatal(err)
	}
	if probs := p.Check(); len(probs) > 0 {
		t.Fatalf("example has problems: %v", probs)
	}
	if _, err := p.BuildSong(48000); err != nil {
		t.Fatal(err)
	}
}

// Every preset the skill's table names must exist.
func TestSkillPresetsExist(t *testing.T) {
	b, err := FS.ReadFile("shed/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, in := range []string{"pluck", "pad", "fm", "wave", "kit", "sampler"} {
		for _, p := range project.Presets(in) {
			have[in+"/"+p.Name] = true
		}
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		c := strings.Split(l, "|")
		if len(c) != 5 || !have[strings.TrimSpace(c[1])+"/"+strings.Split(strings.TrimSpace(c[3]), ", ")[0]] {
			continue
		}
		in := strings.TrimSpace(c[1])
		for _, name := range strings.Split(strings.TrimSpace(c[3]), ", ") {
			n++
			if !have[in+"/"+name] {
				t.Errorf("SKILL.md names %s preset %q, which does not exist", in, name)
			}
		}
	}
	if n < 20 {
		t.Fatalf("only found %d presets in the table; did the table move?", n)
	}
}
