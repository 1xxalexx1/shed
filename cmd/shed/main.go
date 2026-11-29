// Command shed is a small keyboard-driven DAW for the terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/1xxalexx1/shed/internal/config"
	"github.com/1xxalexx1/shed/internal/device"
	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/export"
	"github.com/1xxalexx1/shed/internal/project"
	"github.com/1xxalexx1/shed/internal/ui"
	"github.com/1xxalexx1/shed/internal/wav"
)

var version = "0.0.0-dev"

const usage = `shed - a band in your terminal

Usage:
  shed                               open the app (untitled.shed)
  shed NAME                          open NAME.shed, or start it as a new song
  shed render PROJECT -o OUT.wav     render to WAV without the app
  shed new NAME                      create NAME.shed/ on disk without opening it
  shed check PROJECT                 validate a project and summarise it (for scripts and agents)
  shed format                        print the project file format reference
  shed skill [DIR]                   print the agent skill, or install it into DIR
  shed config                        show where settings live and every option
  shed version

Render flags:
  -o FILE      output WAV (default: PROJECT/renders/<name>.wav)
  -bits B      16, 24, or 32f (default 24)
  -rate HZ     44100 or 48000 (default 48000)
  -loop        render only the loop region
  -tail SEC    max release tail after the end (default 4)
  -stems       one WAV per track, in OUT-stems/ (master effects bypassed)
  -midi        write a MIDI file (OUT.mid) of the arrangement instead
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, errProblems) {
			os.Exit(1) // the report already said what
		}
		fmt.Fprintln(os.Stderr, "shed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return cmdOpen("untitled.shed")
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
	case "check":
		return cmdCheck(args[1:])
	case "format":
		fmt.Print(project.Reference())
		return nil
	case "skill":
		return cmdSkill(args[1:])
	case "config":
		return cmdConfig()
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
	stems := fs.Bool("stems", false, "write one WAV per track instead of a mix")
	asMIDI := fs.Bool("midi", false, "write a MIDI file of the arrangement instead of audio")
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
	for _, w := range p.Warnings {
		fmt.Fprintln(os.Stderr, "shed: warning:", w)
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
	if *asMIDI {
		if *out == "" {
			os.MkdirAll(filepath.Join(dir, "renders"), 0o755)
			*out = filepath.Join(dir, "renders", p.Name+".mid")
		}
		if err := p.MIDI().WriteFile(*out); err != nil {
			return err
		}
		fmt.Printf("Wrote %s.\n", *out)
		return nil
	}
	if *out == "" {
		os.MkdirAll(filepath.Join(dir, "renders"), 0o755)
		*out = filepath.Join(dir, "renders", p.Name+".wav")
	}
	song, err := p.BuildSong(float64(*rate))
	if err != nil {
		return err
	}
	opts := export.Options{Rate: *rate, Format: format, Start: start, End: end, MaxTail: *tail}
	if *stems {
		sdir := *out
		if strings.HasSuffix(sdir, ".wav") {
			sdir = strings.TrimSuffix(sdir, ".wav") + "-stems"
		}
		names := make([]string, len(p.Tracks))
		for i, t := range p.Tracks {
			names[i] = t.Name
		}
		files, err := export.Stems(sdir, names, func() (*engine.Song, error) { return p.BuildSong(float64(*rate)) }, opts)
		if err != nil {
			return err
		}
		fmt.Printf("Wrote %d stems to %s.\n", len(files), sdir)
		return nil
	}
	secs, err := export.WAV(*out, song, opts)
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%.1f s, %s).\n", *out, secs, *bits)
	return nil
}

func cmdOpen(dir string) error {
	isNew := false
	if _, err := os.Stat(dir); os.IsNotExist(err) && !strings.HasSuffix(dir, ".shed") {
		if _, err := os.Stat(dir + ".shed"); err == nil {
			dir += ".shed"
		}
	}
	var p *project.Project
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		// Like vim: a name that doesn't exist yet is a new song, written on :w.
		dir = projectDir(dir)
		p = project.NewStarter(strings.TrimSuffix(filepath.Base(dir), ".shed"))
		isNew = true
	} else {
		var err error
		if p, err = project.Load(dir); err != nil {
			return fmt.Errorf("couldn't open %s: %w", dir, err)
		}
	}
	cfg, cfgErr := config.Load(config.Path())
	rate := 48000
	if cfg.SampleRate != 0 {
		rate = cfg.SampleRate
	}
	song, err := p.BuildSong(float64(rate))
	if err != nil {
		return err
	}
	eng := engine.New(float64(rate), song)
	out, err := device.OpenOutput(eng, device.Config{SampleRate: rate, BufferFrames: cfg.BufferFrames})
	note := ""
	if err != nil {
		note = err.Error() + " Running silent."
		out, err = device.OpenOutput(eng, device.Config{SampleRate: rate, Null: true})
		if err != nil {
			return err
		}
	}
	defer out.Close()
	m := ui.New(p, dir, eng, song).WithConfig(cfg, config.Path())
	m = m.WithRecorder(func(path string, rate int) (ui.Recorder, error) {
		return device.StartRecording(path, device.Config{SampleRate: rate})
	})
	midiNote := ""
	ins, merrs := device.OpenMIDIInputs()
	if len(ins) > 0 {
		ch := make(chan device.MIDIMsg, 256)
		var names []string
		for _, in := range ins {
			in.Listen(ch)
			defer in.Close()
			names = append(names, in.Name)
		}
		m = m.WithMIDI(ch, names)
		midiNote = "MIDI in: " + strings.Join(names, ", ") + "."
	} else if len(merrs) > 0 && runtime.GOOS == "linux" {
		midiNote = "Couldn't open MIDI input: " + merrs[0].Error()
	}
	if len(p.Warnings) > 0 && note == "" {
		note = p.Warnings[0]
		if len(p.Warnings) > 1 {
			note += fmt.Sprintf(" (+%d more)", len(p.Warnings)-1)
		}
	}
	if !isNew && ui.AutosaveNewer(dir) {
		note = "Found an autosave newer than the saved song. :recover to load it."
	}
	if isNew {
		m = m.Unsaved()
		if note == "" {
			note = "New song. Press space to play, :w to save as " + dir + ". New here? :tutorial"
		}
	}
	if midiNote != "" {
		note = strings.TrimSpace(note + " " + midiNote)
	}
	if cfgErr != nil {
		note = strings.TrimSpace("Settings ignored: " + cfgErr.Error() + " " + note)
	}
	if note != "" {
		m = m.WithStatus(note)
	}
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.Mouse == nil || *cfg.Mouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	_, err = tea.NewProgram(m, opts...).Run()
	return err
}
