# shed — Specification

Status: draft v0.1 · 2026-11-28

## 1. What it is

`shed` is a small digital audio workstation that runs in the terminal. Think
GarageBand's "make a song in an afternoon" loop — tracks, built-in instruments,
a piano roll, a drum grid, a mixer, export — rendered as a keyboard-driven TUI.

It is not Ableton, not a tracker clone, and not a plugin host. It is the
woodshed: a place to sketch ideas quickly without leaving the terminal.

## 2. Goals and non-goals

### Goals
- Sketch a 4–8 track song entirely from the keyboard.
- Usable sound out of the box: built-in synths, a drum kit, and sample playback.
- Single static Go binary. No runtime dependencies beyond the system audio API.
- Human-readable project files that diff well in git.
- Offline render to WAV that matches live playback sample-for-sample.

### Non-goals (v1)
- VST/LV2/CLAP plugin hosting.
- Multitrack audio recording beyond one mono/stereo input at a time.
- Time-stretching, pitch-correction, comping.
- Video, notation/score view, collaboration.
- Mouse-first UX (mouse is a convenience, never required).

## 3. Users

- Terminal-dwellers who want to make music without context-switching to a GUI.
- Beginners who find full DAWs overwhelming — fewer knobs, sane defaults.
- People on low-spec or remote machines (SSH + local audio is out of scope,
  but render-to-WAV over SSH works).

## 4. Core concepts

| Concept    | Definition |
|------------|------------|
| Project    | One song. Tempo, time signature, key, tracks, arrangement. One directory on disk. |
| Track      | A lane with one instrument (or audio source), a mixer channel, and clips. Types: `synth`, `drums`, `sampler`, `audio`. |
| Clip       | A region on a track's timeline. MIDI clips hold notes; audio clips reference a sample file. Clips can loop. |
| Pattern    | A reusable MIDI clip body. Clips reference patterns, so editing one updates every instance (toggle: "make unique"). |
| Instrument | A built-in sound generator with a small fixed parameter set and presets. |
| Effect     | A built-in insert on a channel. Max 4 per channel in v1. |
| Bus        | Master bus only in v1. |

Time is stored in ticks at 960 PPQ. Positions shown to the user as `bar.beat.tick`.

## 5. Screens and layout

Minimum terminal: 100×30. Target: 140×40. Layout reflows; below minimum shows a
"make the window bigger" notice rather than a broken UI.

```
┌ shed ─ untitled.shed ─ 120 BPM 4/4 C maj ───────────── ▶ 002.3.480 ─ ● REC ┐
│ TRACKS          │ 1       2       3       4       5       6       7        │
│ 1 Drums   M S ▮ │ [beat A ][beat A ][beat A ][beat B ]                     │
│ 2 Bass    M S ▮ │ [bass1        ][bass1        ]                           │
│ 3 Keys    M S ▮ │         [chords                        ]                 │
│ 4 Vox     M S ▮ │                 ~~~~~~~~~~~~~~~                          │
├─────────────────┴──────────────────────────────────────────────────────────┤
│ EDITOR: Piano roll — bass1                                                 │
│ C3 │■■■■    ■■                                                             │
│ B2 │                                                                       │
│ A2 │        ■■■■    ■■■■                                                   │
├────────────────────────────────────────────────────────────────────────────┤
│ ? help  space play  r rec  tab focus  e edit  m mixer  :cmd                │
└────────────────────────────────────────────────────────────────────────────┘
```

### 5.1 Arrange view (default)
- Track list on the left: name, mute, solo, arm, level meter.
- Timeline on the right: clips as labelled blocks, playhead, loop region,
  bar ruler. Horizontal zoom in fixed steps (1 bar … 1/16 per cell).
- Actions: add/delete/rename track, create/split/duplicate/move/resize clips,
  set loop region, jump to marker.

### 5.2 Piano roll
- Rows are pitches, columns are grid steps. Notes drawn with block glyphs;
  velocity shown by shade (`░▒▓█`).
- Cursor-based editing: move, insert at grid size, extend/shorten, transpose,
  velocity up/down, quantize selection, select by range.
- Optional scale highlighting from project key; "scale lock" snaps input.

### 5.3 Drum grid
- Step sequencer: rows are kit pieces, columns are steps (16 default, 8–64).
- Toggle steps, per-step velocity, per-row mute, swing amount per pattern.

### 5.4 Mixer
- One strip per track plus master: volume (dB), pan, mute/solo, effect slots,
  peak meter.
- Effects edited in a modal with labelled parameters and a preset list.

### 5.5 Instrument panel
- Parameters for the selected track's instrument, preset browser, audition key.

### 5.6 Browser
- File picker for samples and projects, scoped to the project dir and a
  configurable library dir. Preview on highlight.

### 5.7 Command line
- `:` opens a vim-style prompt: `:bpm 96`, `:key D min`, `:export out.wav`,
  `:w`, `:q`, `:track add synth Lead`. Every keybinding maps to a command so
  the command line is the escape hatch.

### 5.8 Help
- `?` shows context-sensitive keybindings for the focused pane.

## 6. Input

- Keyboard is primary. Default bindings are plain keys; an optional vim-ish
  layer (`hjkl`) is on by default and can be turned off in config.
- Musical typing: in record/audition mode the `a s d f …` row plays a
  chromatic octave (`z`/`x` shift octave), like GarageBand's "Musical Typing".
  Terminals don't send key-up events reliably, so typed notes get a fixed
  length (default: one grid step) — documented, not hidden.
- MIDI input from hardware controllers (note on/off, velocity, sustain, mod
  wheel) when a device is present. Real key-up timing comes from MIDI.
- Mouse: click to focus/select, scroll to pan/zoom. Optional.

## 7. Audio engine

### 7.1 Model
- Pull-based graph rendered in fixed blocks (default 256 frames, 48 kHz,
  float32 stereo internally).
- Per block: sequencer emits events → instruments render → channel inserts →
  pan/volume → master inserts → output.
- Audio thread never allocates, never locks a mutex shared with the UI, never
  does I/O. UI → engine communication goes through a lock-free command queue;
  engine → UI (playhead, meters) through atomics / a ring buffer polled at UI
  frame rate (~30 fps).
- Sample-accurate event timing within a block.

### 7.2 Built-in instruments (v1)
| Name     | Description |
|----------|-------------|
| `pluck`  | Subtractive: 2 osc (saw/square/tri/sine), detune, LP filter + env, amp ADSR. Covers bass, lead, keys. |
| `pad`    | Same core, 4-voice unison, slow envelopes, built-in chorus. |
| `fm`     | 2-operator FM for bells, e-piano, metallic bass. |
| `kit`    | Drum machine: synthesized kick/snare/hat/clap/tom, each with tune/decay/level. Can swap any row for a sample. |
| `sampler`| One-shot or chromatic playback of a WAV, with root note, ADSR, loop points. |

Polyphony: 16 voices per instrument, oldest-voice stealing.

### 7.3 Built-in effects (v1)
`eq3` (low/mid/high shelf/bell), `comp` (simple feed-forward compressor),
`delay` (tempo-synced, feedback, filter), `reverb` (Freeverb-style),
`drive` (soft clip), `filter` (LP/HP/BP with optional LFO).

### 7.4 Recording
- One armed `audio` track records from the default input device to a WAV in
  `samples/` inside the project.
- Count-in (1 bar default) and metronome.
- MIDI recording into the armed instrument track's current clip, with optional
  input quantize.

### 7.5 Export
- `:export file.wav` renders offline (faster than realtime, same code path as
  live playback). 16/24-bit PCM or 32-bit float, 44.1/48 kHz.
- Export loop region or whole song. Optional per-track stems.
- `shed render project.shed -o out.wav` works headless (no TTY needed).

## 8. Project format

A project is a directory:

```
my-song.shed/
  project.toml      # tempo, signature, key, tracks, mixer, arrangement
  patterns/*.toml   # one file per MIDI pattern
  samples/          # recorded and imported audio (copied in on import)
  renders/          # exports (git-ignorable)
```

- TOML, stable key order, one note per line in pattern files so diffs are
  readable.
- `format_version` field; older versions migrate forward on load, never
  silently downgrade.
- Autosave to `project.toml.autosave` every 60 s and on quit; offered on next
  open if newer than the saved file.
- Undo/redo: command-based history, 200 steps, not persisted across sessions.

## 9. Configuration

`$XDG_CONFIG_HOME/shed/config.toml`: audio device, buffer size, sample rate,
library dir, theme, keybinding overrides, vim layer on/off.

## 10. Architecture (Go)

```
cmd/shed/           entry point, flags, subcommands (open, new, render)
internal/ui/        Bubble Tea models per pane, layout, theme
internal/engine/    graph, voices, block renderer, transport, command queue
internal/dsp/       oscillators, filters, envelopes, effects (pure, testable)
internal/inst/      built-in instruments
internal/seq/       sequencer, timing, quantize, swing
internal/project/   load/save/migrate, undo history
internal/device/    audio + MIDI I/O adapters
```

Candidate dependencies (to be confirmed by a spike, §13):
- TUI: `github.com/charmbracelet/bubbletea`, `lipgloss`, `bubbles`.
- Audio out/in: `github.com/gen2brain/malgo` (miniaudio, cgo, supports
  capture) — fallback `github.com/ebitengine/oto/v3` for playback-only.
- MIDI: `gitlab.com/gomidi/midi/v2` with the `rtmididrv` driver.
- WAV: `github.com/go-audio/wav`.
- TOML: `github.com/BurntSushi/toml` or `github.com/pelletier/go-toml/v2`.

DSP code is pure Go, no cgo. Only `internal/device` touches cgo.

## 11. Platforms

Linux (PipeWire/PulseAudio/ALSA via miniaudio) is primary. macOS (CoreAudio)
second. Windows (WASAPI, Windows Terminal) best-effort.

## 12. Quality bar

- No audible dropouts at 256-frame buffer on a 4-core laptop with 8 tracks,
  2 effects each.
- UI stays responsive (<50 ms input-to-redraw) during playback.
- DSP units have golden-output tests; offline render is deterministic and
  tested against a reference WAV checksum.
- Engine has a race-detector-clean test run (`go test -race ./...`).
- Every screen usable in a 16-colour terminal; truecolor is an enhancement.

## 13. Milestones

| #  | Name           | Done when |
|----|----------------|-----------|
| M0 | Spike          | A Go binary plays a sine through malgo while a Bubble Tea UI updates a playhead without glitches. Picks the audio library. |
| M1 | Beep           | Transport, one `pluck` track, piano roll, save/load, WAV export. |
| M2 | Beat           | `kit` + drum grid, multiple tracks, arrange view with clips and loops. |
| M3 | Band           | Mixer, effects, `pad`, `fm`, `sampler`, musical typing, undo/redo. |
| M4 | Booth          | Audio + MIDI recording, metronome, count-in, stems export. |
| M5 | Polish         | Themes, config, help overlay, presets, docs, release binaries. |

## 14. Open questions

- malgo (cgo, capture) vs oto (pure Go, playback only): does cgo hurt the
  "single static binary" goal badly enough to drop recording from v1?
- Should patterns default to linked (GarageBand-ish) or unique (simpler mental
  model)?
- Ship a small CC0 sample pack in-repo, or download on first run?
