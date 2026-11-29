---
name: shed
description: Write, edit, check, and render songs for shed, the terminal DAW. Use when asked to make music, beats, a song, a loop, a bassline, chords, or a melody as a .shed project, or to change an existing .shed project (tracks, notes, instruments, presets, effects, tempo).
---

# Writing shed projects

A shed project is a directory `NAME.shed/` of plain TOML files:

```
song.shed/
  project.toml        tempo, loop, tracks (instrument, mixer, effects, clips)
  patterns/NAME.toml  one note pattern per file; clips place them on the timeline
  samples/            WAVs used by sampler and audio tracks
```

`example.shed/` next to this file is a complete, commented song (8 bars,
drums, bass, pad, lead, effects). Copy it as a starting point.

## Workflow

1. Write or edit the files.
2. Run `shed check song.shed`. It prints a summary and every problem (exit 1
   on problems). Fix everything it reports. Loading errors name the file, the
   note number and the key.
3. Run `shed render song.shed -o song.wav` to hear it. Add `-stems` for one
   WAV per track, or `-midi` for a .mid file of the arrangement.
4. For anything not covered here, run `shed format`. It prints the full
   reference generated from the code: every instrument key with its default
   and range, every preset, every effect parameter. Trust it over memory.

Never invent keys. Unknown keys are errors.

## Time is in ticks

960 ticks per quarter note. In 4/4:

| value | ticks |
|---|---|
| bar | 3840 |
| half | 1920 |
| quarter (beat) | 960 |
| 1/8 | 480 |
| 1/16 | 240 |
| 1/8 triplet | 320 |

Bar N (1-based) starts at `(N-1) * 3840`. Note ticks are relative to the
pattern start, and `0 <= tick < length`. A note is cut off at the pattern
end. A clip longer than its pattern loops the pattern, so a 1-bar beat in an
8-bar clip plays 8 times.

## Notes

`{ tick = 0, len = 480, pitch = "A2", vel = 100 }`. `pitch` is a name (C4 is
middle C, MIDI 60; `#` sharp, `b` flat: `"F#3"`, `"Bb2"`) or a MIDI number.
`vel` is 1-127 and defaults to 100. Vary velocity: accents 110-127, ghost
notes 50-70.

Drum tracks (`instrument = "kit"`) use fixed notes:

| piece | note |
|---|---|
| kick | C2 |
| snare | D2 |
| clap | D#2 |
| closed hat | F#2 |
| open hat | A#2 |
| low tom | A2 |
| high tom | D3 |

Drum hits only need a short `len` (120-240). Pattern `swing` (0-1) delays
every second 1/16; 0.1-0.3 sounds human.

## Tracks

```toml
[[tracks]]
name = "Bass"
instrument = "pluck"      # pluck, pad, fm, wave, kit, sampler, or none (audio)
preset = "Sub bass"       # optional; see `shed format` for every preset
volume_db = -2.0          # optional; 0 is unity
pan = 0.0                 # -1 left .. 1 right
[tracks.pluck]            # optional; only the keys you want to change
cutoff_hz = 800.0

[[tracks.effects]]        # up to 4, in order
type = "reverb"
params = { mix = 0.3 }    # omitted params keep their defaults

[[tracks.clips]]
start = 0                 # song ticks
length = 15360            # 4 bars
pattern = "bass"          # file patterns/bass.toml
```

- `type` is inferred from `instrument`, and every instrument key you leave
  out takes the preset's value (or the default). Start from a preset and
  change a few keys rather than writing whole blocks.
- Wavetable (`wave`) arrays `osc` (2), `env` (3), `lfo` (2) and `mod` (8)
  merge by position: the first `[[tracks.wave.osc]]` changes oscillator 1,
  the second oscillator 2, and each entry only changes the keys it gives.
- Automation: `[[tracks.automation]]` with `param = "volume"` (dB added to
  the track's `volume_db`, -48..6) or `"pan"` (-1..1, replaces `pan`) and
  `points = [{ tick = 0, value = -24.0 }, { tick = 15360, value = 0.0 }]`.
  Points are linear in between and must have increasing ticks. Use them for
  fade-ins, swells and builds.
- Markers name sections on the ruler: `[[markers]]` with `tick` (song ticks)
  and `name` (1-24 characters), e.g. intro, verse, drop. Add them for any
  song with sections.
- Clips on one track must not overlap; `shed check` warns if they do.
- Every pattern name in a clip needs a matching `patterns/NAME.toml` whose
  `name` equals the file name (`[A-Za-z0-9_-]`).
- Effects: `eq3`, `comp`, `drive`, `filter`, `chorus` (pads, keys), `delay` (time in beats: 0.75 is
  a dotted 1/8), `reverb`. Master effects go in `[[master_effects]]`.

Instrument choice:

| instrument | good for | presets |
|---|---|---|
| pluck | basses, leads, keys | Sub bass, Acid, Square lead, Soft keys |
| pad | slow chords, beds | Warm pad, Strings, Glass, Dark drone |
| fm | e-piano, bells, marimba, FM bass | E-piano, Bell, FM bass, Marimba |
| wave | big modern synths | Supersaw, Reese bass, Wobble, Vowel lead, Evolving pad, Sync lead, Digital pluck, FM growl |
| kit | drums | Default, Tight, Boomy, Lo-fi |

## Making it sound like music

- Pick a key and stay in it. Write chords as stacked notes at the same tick,
  with voice leading: keep common tones and move the other voices by step.
  Pads sit around C3-C5; basses play roots around A1-A2; leads around C4-C6.
- Keep the bass on the chord root, with rhythm. Let leads breathe: leave
  rests, and repeat and vary short motifs.
- Gain staging: synth tracks around -3 to -8 dB and drums near 0 keep the
  mix from clipping. After rendering, check that the peak sits below 0 dBFS.
- Reverb or delay on pads and leads, little or none on kick and bass.

## Editing an existing project

Read `project.toml` and the patterns you change, edit the TOML in place, then
run `shed check`. The app rewrites files in a canonical layout when it saves,
so comments you add are not kept. The app has an autosave in `.autosave/`;
don't edit that.
