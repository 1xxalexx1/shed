package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/1xxalexx1/shed/internal/config"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/seq"
	"github.com/1xxalexx1/shed/skills"
)

// errProblems makes check exit non-zero after printing its own report.
var errProblems = errors.New("problems found")

func cmdCheck(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: shed check PROJECT")
	}
	dir := projectDir(args[0])
	p, err := project.Load(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	fmt.Print(checkReport(p))
	if len(p.Check()) > 0 {
		return errProblems
	}
	return nil
}

// checkReport is a summary of a loaded project and anything worth fixing.
func checkReport(p *project.Project) string {
	var b strings.Builder
	bar := int64(seq.PPQ * p.TimeSig[0])
	end := p.Length()
	secs := float64(end) / seq.PPQ * 60 / p.BPM
	fmt.Fprintf(&b, "%s: %g BPM %d/%d, %d tracks, %d patterns, %.1f bars (%.1f s)\n",
		p.Name, p.BPM, p.TimeSig[0], p.TimeSig[1], len(p.Tracks), len(p.Patterns), float64(end)/float64(bar), secs)
	for i, t := range p.Tracks {
		desc := t.Inst
		if t.Preset != "" {
			desc += " (" + t.Preset + ")"
		}
		var fx []string
		for _, e := range t.Effects {
			fx = append(fx, e.Type)
		}
		line := fmt.Sprintf("  %d %-12s %-22s %2d clips", i+1, t.Name, desc, len(t.Clips))
		if len(fx) > 0 {
			line += "  fx: " + strings.Join(fx, ", ")
		}
		if t.Mute {
			line += "  muted"
		}
		b.WriteString(line + "\n")
	}
	names := make([]string, 0, len(p.Patterns))
	for n := range p.Patterns {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		pat := p.Patterns[n]
		fmt.Fprintf(&b, "  pattern %-12s %g bars, %d notes\n", n, float64(pat.Len)/float64(bar), len(pat.Notes))
	}
	if probs := p.Check(); len(probs) > 0 {
		b.WriteString("\nProblems:\n")
		for _, s := range probs {
			b.WriteString("  - " + s + "\n")
		}
	} else {
		b.WriteString("OK\n")
	}
	return b.String()
}

// cmdSkill prints SKILL.md, or with a directory installs the whole skill
// (SKILL.md and the example project) as DIR/shed/.
func cmdSkill(args []string) error {
	switch len(args) {
	case 0:
		b, err := skills.FS.ReadFile("shed/SKILL.md")
		if err != nil {
			return err
		}
		os.Stdout.Write(b)
		return nil
	case 1:
	default:
		return errors.New("usage: shed skill [DIR]   e.g. shed skill ~/.claude/skills")
	}
	root := filepath.Join(args[0], "shed")
	err := fs.WalkDir(skills.FS, "shed", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(args[0], filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := skills.FS.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		return err
	}
	fmt.Printf("Installed the shed skill in %s\n", root)
	return nil
}

func cmdConfig() error {
	path := config.Path()
	c, err := config.Load(path)
	if _, statErr := os.Stat(path); statErr != nil {
		fmt.Printf("Settings file: %s (not created yet; all defaults)\n", path)
	} else {
		fmt.Printf("Settings file: %s\n", path)
	}
	if err != nil {
		fmt.Printf("It has a problem, so shed ignores it: %v\n", err)
	}
	fmt.Printf("\nOptions (uncomment and edit; :theme NAME in the app also saves the theme):\n\n%s", config.Example)
	if c != (config.Config{}) {
		fmt.Println("\n(Your file sets some of these; it wins over the defaults.)")
	}
	return nil
}
