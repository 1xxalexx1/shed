package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1xxalexx1/shed/internal/project"
)

func TestSkillInstallAndCheck(t *testing.T) {
	dir := t.TempDir()
	if err := cmdSkill([]string{dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "shed", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	ex := filepath.Join(dir, "shed", "example.shed")
	if err := cmdCheck([]string{ex}); err != nil {
		t.Fatalf("check example: %v", err)
	}
	p, _ := project.Load(ex)
	p.Tracks[1].Clips = append(p.Tracks[1].Clips, p.Tracks[1].Clips[0])
	p.Tracks[1].Pluck.Cutoff = 1e6
	r := checkReport(p)
	if !strings.Contains(r, "overlap") || !strings.Contains(r, "cutoff_hz = 1e+06 is outside") {
		t.Fatalf("report:\n%s", r)
	}
}
