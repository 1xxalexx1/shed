```
     _              _
 ___| |__   ___  __| |
/ __| '_ \ / _ \/ _` |
\__ \ | | |  __/ (_| |
|___/_| |_|\___|\__,_|
```

**A band in your terminal.**

`shed` is a small, keyboard-driven DAW that runs in your terminal, written in Go.
Tracks, built-in synths, a drum machine, a piano roll, a mixer with effects, and
WAV export: GarageBand's sketch-a-song-in-an-afternoon loop, without leaving
the shell.

```
 ▟▀▙ shed ─ demo ─ 100 BPM 4/4 A min                                             ■ 001.3.480 ⟲ ········
┌──────────────────────────────────────────────────────────────────────────────────────────────────────┐
│TRACKS                │1···2···3···4···5···6···7···8···9···10··11··12··13··14··15··16··17··18··19··20·│
│1 Drums     M S ······│[beat1                          ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊  │
│2 Bass      M S ······│[bass1                          ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊  │
│3 Keys      M S ······│[chords1                        ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊   ┊  │
│                      │                                                                               │
└──────────────────────────────────────────────────────────────────────────────────────────────────────┘
┌──────────────────────────────────────────────────────────────────────────────────────────────────────┐
│EDITOR: Drum grid — Drums / beat1  16 steps  swing 25%  Kick step 1  vel 120                          │
│             1  2  3  4   5  6  7  8   9  10 11 12  13 14 15 16                                       │
│Kick       M ██ ·· ·· ··  ·· ·· ·· ··  ██ ·· ██ ··  ·· ·· ·· ··                                       │
│Snare      M ·· ·· ·· ··  ██ ·· ·· ··  ·· ·· ▁▁ ··  ██ ·· ·· ··                                       │
│Clap       M ·· ·· ·· ··  ·· ·· ·· ··  ·· ·· ▁▁ ··  ·· ·· ·· ··                                       │
│Hat        M ▓▓ ·· ▒▒ ··  ▓▓ ·· ▒▒ ··  ▓▓ ·· ▒▒ ··  ▓▓ ·· ·· ··                                       │
│Open hat   M ·· ·· ·· ··  ·· ·· ·· ··  ·· ·· ▁▁ ··  ·· ·· ▓▓ ··                                       │
│Tom low    M ·· ·· ·· ··  ·· ·· ·· ··  ·· ·· ▁▁ ··  ·· ·· ·· ··                                       │
```

## What's in the shed

- **Arrange view**: tracks, clips, loop region, playhead, meters. Clips share
  patterns (edit one, every copy changes) until you make one unique.
  `J`/`K` reorder tracks, `H`/`L` slide a whole track in time, and
  `alt+h/j/k/l` move a clip in time or onto the track above or below
  (`< >` and `{ }` do the same without a modifier; see the Mac note below).
- **Piano roll** with velocity shading, and a **drum grid** step sequencer
  with per-step velocity, swing, 8 to 64 steps, and row copy/paste (y/p).
- **Instruments**: `pluck` (two-oscillator subtractive), `pad` (unison +
  chorus), `fm` (two-operator), a synthesized drum `kit`, a `sampler` that
  plays your WAVs, and `wave`, a wavetable synth (below). Each has presets
  and an editable parameter panel.
- **`wave`**: two oscillators morphing through 8 built-in band-limited
  wavetables (basic, pulse, harmonics, vowel, sync, fold, steps, organ),
  up to 8 unison voices each with detune and stereo spread, sync / bend /
  mirror / FM warps, sub and noise, a driven 12/24 dB multimode filter,
  three envelopes, two LFOs with tempo sync, an 8-slot mod matrix, and
  mono legato with glide. The panel shows both oscillators' waveforms live
  and the active mod routes. Presets include Supersaw, Reese bass, Wobble,
  Vowel lead, Evolving pad, Sync lead, Digital pluck, and FM growl.
- **Mixer**: volume, pan, mute/solo, and four effect slots per track plus
  master. Effects: EQ, compressor, drive, filter with LFO, chorus, tempo-synced
  delay, reverb.
- **Musical typing**: press `i` and the home row is a keyboard. Step-enter
  notes into the piano roll or drum grid, or play along while it loops.
  Hold a key for a longer note. Terminals don't report key releases, so
  shed reads the key repeat; if your OS repeat delay is unusual, set
  `key_repeat_delay_ms` in the config.
- **Recording**: `R` counts in (1 bar by default) and records what you play
  into the selected track, quantized to 1/16 unless you say otherwise; with
  the loop on, every pass overdubs. `C` toggles the metronome. A whole take
  is one undo step.
- **Audio tracks**: record your mic or interface with `R` (takes land in
  `samples/` as 24-bit WAVs, with an input meter while recording), or drop a
  WAV in with `:sample`. Audio clips show a waveform and can be moved,
  trimmed, and split; a new take replaces what it overlaps. There's no
  latency compensation or input monitoring yet, so takes can sit a few
  milliseconds late.
- **MIDI keyboards** (Linux): plugged-in controllers are picked up at start
  with no extra software (shed reads the kernel's raw MIDI ports). They play
  the selected track, step-enter into an open editor, and record with real
  note lengths and sustain pedal. macOS MIDI isn't done yet.
- **Automation**: `A` opens a lane under the track for volume or pan over
  time. Move along it and raise or lower the value; points ramp smoothly.
- **Undo/redo** (200 steps), **autosave** with recovery, vim-style `:`
  commands with tab completion (including file paths), and `?` help for
  whatever pane you're in.
- **Mouse works too**: click a track or a spot on the timeline, double-click
  a clip to open it (or empty space to make one), click M/S, click the ruler
  to move the playhead, click notes and drum steps on and off, click or drag
  along an instrument slider, and scroll to nudge values.
- **New? Type `:tutorial`.** A guided first song on the status line; each
  step moves on by itself once you've done it.
- **Lost? Press `ctrl+p`** (or `F1`, if your terminal keeps ctrl+p). Every action is listed there and searchable
  ("reverb", "tempo", "record"); enter runs it, and the key on the right
  is the shortcut for next time. The bottom line always shows the keys for
  the pane you're in.
- **MIDI files**: `:export midi` writes the arrangement as a .mid (drums on
  channel 10) for any other DAW; `:import song.mid` brings one in as new
  tracks, drums included.
- **Export** the mix or per-track stems to WAV, from the app or headless
  (`shed render`), which works fine over SSH.
- **Project files are plain TOML**, one note per line, so songs diff nicely
  in git.

## Install

There are no prebuilt binaries yet; build it from source. You need Go 1.24+
and a C compiler (audio goes through [miniaudio](https://miniaud.io) via cgo;
on macOS that's the Xcode command line tools). No audio dev packages are
needed: miniaudio finds PipeWire, PulseAudio, ALSA, or CoreAudio at runtime.

```sh
go install github.com/1xxalexx1/shed/cmd/shed@latest   # puts shed in ~/go/bin
```

or from a clone:

```sh
git clone https://github.com/1xxalexx1/shed
cd shed
go build -o shed ./cmd/shed
./shed
```

A copied `./shed` doesn't update itself: after `git pull`, build again.

Linux is the main platform, macOS works, Windows is best-effort. Use a
terminal at least 100×30.

### Mac notes

- **Option keys**: Terminal.app and iTerm2 type characters for Option+letter
  unless told otherwise. shed understands the US-layout ones (`˙ ∆ ˚ ¬`), so
  Option+hjkl moves clips there. On other layouts turn on "Use Option as
  Meta key" (Terminal: Settings, Profiles, Keyboard; iTerm2: Profiles, Keys,
  Left Option key: Esc+), or use `< >` and `{ }`.
- **MIDI keyboards** aren't supported on macOS yet; musical typing works.

## Two-minute tour

```text
./shed                     opens with a starter song: drums, bass, keys
space                      play
e                          edit the drum clip under the cursor
hjkl, enter                move around, toggle steps
tab                        back to the tracks
N                          add a track (synth, pad, FM, wavetable, drums, sampler)
n                          new clip on the selected track
j, enter                   select Bass, open its piano roll
space, i, a s d f          stop, then musical typing: step-enter C D E F
                           (while playing, typed notes land at the playhead)
esc, tab, M                stop typing, back to tracks, open the mixer
enter on an fx slot        add a reverb, tweak it with h/l
:w my-song                 save as my-song.shed/
:export                    render to my-song.shed/renders/my-song.wav
```

Press `?` anywhere for the keys of the pane you're in.

## Command line

```text
shed                               open the app (untitled.shed)
shed NAME                          open NAME.shed, or start it as a new song
shed render PROJECT -o OUT.wav     render without the app (-bits 16|24|32f, -rate, -loop, -stems, -midi)
shed new NAME                      create NAME.shed/ on disk without opening it
shed check PROJECT                 validate a project and summarise it (exit 1 on problems)
shed format                        print the file format reference (keys, ranges, presets, effects)
shed skill [DIR]                   print the agent skill, or install it into DIR
shed config                        show where settings live and every option
```

Inside the app, `:` opens the command line (tab completes commands, names
and file paths):

| Command | Does |
|---|---|
| `:w [name]`, `:q`, `:q!`, `:wq` | save (as), quit |
| `:bpm 96`, `:sig 3`, `:key A min`, `:name TITLE` | song settings |
| `:loop 1 5` | loop bars 1 to 5 |
| `:track add KIND [name]`, `:track rm`, `:track rename NAME` | tracks (pluck pad fm wave drums sampler audio) |
| `:inst pluck\|pad\|fm\|wave` | swap the selected track's synth |
| `:clip PATTERN` | place an existing pattern at the cursor |
| `:mark NAME`, `:mark rm` | section markers on the ruler (`(` `)` jump) |
| `:transpose N`, `:snap [%]`, `:humanize [%]` | piano roll: selection or whole pattern |
| `:sample FILE.wav` | load a sample, or place a WAV on an audio track |
| `:export [file.wav]`, `:export stems`, `:export loop`, `:export midi` | render the song, per-track stems, exactly the loop, or a MIDI file |
| `:import FILE.mid` | add a MIDI file's tracks |
| `:metro on\|off`, `:countin BARS`, `:quantize off\|1/4\|1/8\|1/16\|1/32` | recording |
| `:undo`, `:redo`, `:recover` | history, autosave recovery |
| `:theme NAME`, `:tutorial` | colours, guided tour |

## Settings

`~/.config/shed/config.toml` (`shed config` prints the path and every option):

```toml
theme = "night"        # workshop, night, paper (light terminals), moss
metronome = true
count_in = 1
quantize = "1/16"
mouse = true           # off lets your terminal select text
buffer_frames = 256    # raise it if you hear crackles
key_repeat_delay_ms = 500  # your OS key-repeat delay, for held notes in musical typing
```

`:theme NAME` switches colours live and saves the choice.

## Project format

A song is a directory:

```text
my-song.shed/
  project.toml       tempo, key, tracks, instruments, mixer, effects, clips
  patterns/*.toml    one file per pattern, one note per line
  samples/           WAVs used by sampler and audio tracks, and recorded takes
  renders/           exports
```

```toml
# patterns/bass1.toml
format_version = 1
name = "bass1"
length = 15360

notes = [
  { tick = 0, len = 480, pitch = "A2", vel = 118 },
  { tick = 720, len = 480, pitch = "A2", vel = 100 },
]
```

Time is in ticks at 960 per quarter note. Hand-written files only need what
they change: `type` is inferred from `instrument`, `preset = "Supersaw"`
starts a track from a preset, and any instrument key you leave out keeps its
default. `shed format` prints every key with its range, generated from the
code, and `shed check` tells you exactly what's wrong.

### Let an agent write songs

shed ships an [agent skill](skills/shed/SKILL.md) covering the format, the
check-and-render loop, and a worked example song
([skills/shed/example.shed](skills/shed/example.shed)). Claude Code picks it
up automatically inside this repo. To use it elsewhere:

```sh
shed skill ~/.claude/skills     # installs ~/.claude/skills/shed/
```

Then ask for "a lo-fi beat in D minor as a shed project" and it writes the
files, runs `shed check`, and renders a WAV.

## Status

Pre-alpha, but it makes music. Milestones from the [spec](docs/SPEC.md):

- [x] M0 Spike: audio out, TUI, playhead
- [x] M1 Beep: transport, synth track, piano roll, save/load, WAV export
- [x] M2 Beat: drum kit and grid, multiple tracks, clip editing, loops
- [x] M3 Band: mixer, effects, pad, fm, sampler, musical typing, undo/redo
- [x] M4 Booth: audio and MIDI recording, metronome, count-in, stems
- [x] M5 Polish: themes, config file, release binaries (release builds run on tags via GitHub Actions)

The engine renders offline with the same code as live playback, so exports
match what you hear sample for sample. The audio thread never allocates or
locks; the UI talks to it through a lock-free queue.

- [Specification](docs/SPEC.md)
- [Branding](docs/BRANDING.md)

## Contributing

Bug reports with the keys that got you there are the most useful thing.
Before a pull request: `gofmt -l .` prints nothing, and `go vet ./...` and
`go test -race ./...` pass. `SHED_FUZZ_SEEDS=50 go test ./internal/ui -run
RandomKeys` mashes the UI for longer.

Song files are data: shed refuses sample paths outside the project folder,
so opening a `.shed` from someone else can't read or write files elsewhere.

## License

[MIT](LICENSE). Audio I/O is [miniaudio](https://miniaud.io) (public domain
or MIT-0) through [malgo](https://github.com/gen2brain/malgo); the TUI is
[Bubble Tea](https://github.com/charmbracelet/bubbletea) and friends (MIT).
