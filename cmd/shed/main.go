// Command shed is a small keyboard-driven DAW for the terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/wav"
)

var version = "0.0.0-dev"

const usage = `shed - a band in your terminal

Usage:
  shed new NAME                      create NAME.shed/ with a starter song
  shed render PROJECT -o OUT.wav     render to WAV without a terminal UI
  shed PROJECT                       open a project (UI not built yet)
  shed version

Render flags:
  -o FILE      output WAV (default: PROJECT/renders/<name>.wav)
  -bits B      16, 24, or 32f (default 24)
  -rate HZ     44100 or 48000 (default 48000)
  -loop        render only the loop region
  -tail SEC    max release tail after the end (default 4)
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "shed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	case "version", "--version":
		fmt.Println("shed", version)
		return nil
	case "new":
		return cmdNew(args[1:])
	case "render":
		return cmdRender(args[1:])
	}
	if strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("unknown flag %s. Run 'shed help'", args[0])
	}
	return cmdOpen(args[0])
}

func projectDir(name string) string {
	if strings.HasSuffix(name, ".shed") {
		return name
	}
	return name + ".shed"
}

func cmdNew(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: shed new NAME")
	}
	dir := projectDir(args[0])
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists. Pick another name or open it with 'shed %s'", dir, dir)
	}
	name := strings.TrimSuffix(filepath.Base(dir), ".shed")
	if err := project.NewStarter(name).Save(dir); err != nil {
		return err
	}
	fmt.Printf("Made %s. Try: shed render %s\n", dir, dir)
	return nil
}

func cmdRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	out := fs.String("o", "", "output WAV")
	bits := fs.String("bits", "24", "16, 24, or 32f")
	rate := fs.Int("rate", 48000, "sample rate")
	loopOnly := fs.Bool("loop", false, "render loop region only")
	tail := fs.Float64("tail", 4, "max tail seconds")
	// Allow the project path before or after flags.
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return err
		}
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	if len(pos) != 1 {
		return errors.New("usage: shed render PROJECT [-o OUT.wav]")
	}
	if *rate != 44100 && *rate != 48000 {
		return fmt.Errorf("rate %d not supported. Use 44100 or 48000", *rate)
	}
	format, err := wav.ParseFormat(*bits)
	if err != nil {
		return err
	}
	dir := pos[0]
	p, err := project.Load(dir)
	if err != nil {
		return fmt.Errorf("couldn't open %s: %w", dir, err)
	}
	start, end := int64(0), p.Length()
	if *loopOnly {
		if p.Loop.End <= p.Loop.Start {
			return errors.New("project has no loop region")
		}
		start, end = p.Loop.Start, p.Loop.End
	}
	if end <= start {
		return errors.New("nothing to render: the project has no clips")
	}
	if *out == "" {
		os.MkdirAll(filepath.Join(dir, "renders"), 0o755)
		*out = filepath.Join(dir, "renders", p.Name+".wav")
	}
	song, err := p.BuildSong(float64(*rate))
	if err != nil {
		return err
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	enc, err := wav.NewEncoder(f, *rate, format)
	if err != nil {
		f.Close()
		return err
	}
	err = engine.RenderOffline(float64(*rate), song, engine.RenderOptions{Start: start, End: end, MaxTail: *tail}, enc.Write)
	if err == nil {
		err = enc.Close()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(*out)
		return err
	}
	fmt.Printf("Wrote %s (%.1f s, %s).\n", *out, float64(enc.Frames())/float64(*rate), *bits)
	return nil
}

func cmdOpen(dir string) error {
	if _, err := project.Load(dir); err != nil {
		return fmt.Errorf("couldn't open %s: %w", dir, err)
	}
	return errors.New("the terminal UI isn't built yet. Use 'shed render' for now")
}
