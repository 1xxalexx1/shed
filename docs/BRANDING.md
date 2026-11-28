# shed — Branding

## Name

**shed** — lowercase, always. The binary, the repo, the project file
extension (`.shed`), and the word in prose are all `shed`.

Two meanings, both intended:
1. A shed is the garage's smaller, scruffier cousin. You make music in it.
2. "Woodshedding" is musician slang for practising alone until you're good.

## Tagline

> **A band in your terminal.**

Alternates:
- "Woodshed your ideas."
- "Tracks, beats, and a piano roll. No mouse required."

## Voice

- Plain, warm, a bit wry. Talks like a bandmate, not a manual.
- Short sentences. Imperatives in help text: "Press space to play."
- No hype words ("revolutionary", "powerful", "seamless"). No emojis.
- Errors say what happened and what to do:
  "Couldn't open audio device 'default'. Check `:devices` or set one in config."

## Logo

ASCII wordmark, used in the splash screen and README:

```
     _              _
 ___| |__   ___  __| |
/ __| '_ \ / _ \/ _` |
\__ \ | | |  __/ (_| |
|___/_| |_|\___|\__,_|
```

Compact mark for narrow places (status bar, favicon-ish uses):

```
▟▀▙ shed
```

The roof-shaped glyph `▟▀▙` is the shed. Keep it monochrome.

## Colour

Warm workshop palette: timber, rust, and a tape-light green. Defined as
truecolor hex with a 16-colour ANSI fallback so the app never depends on
truecolor.

| Role            | Name         | Hex       | ANSI fallback   |
|-----------------|--------------|-----------|-----------------|
| Background      | Soot         | `#1c1a17` | default bg      |
| Surface / panes | Plank        | `#2a2620` | black (0)       |
| Text            | Sawdust      | `#e8dcc4` | white (7)       |
| Muted text      | Grain        | `#8a7f6d` | bright black (8)|
| Accent / focus  | Rust         | `#c8643b` | red (1)         |
| Playhead        | Amber        | `#f0b44c` | yellow (3)      |
| Play / OK       | Tape         | `#8fbf6a` | green (2)       |
| Record          | Red light    | `#e0453a` | bright red (9)  |
| Selection       | Patina       | `#5f9e98` | cyan (6)        |
| Meter hot       | Amber → Red light gradient | | yellow → red |

Track colours (cycled per track): Rust, Patina, Amber, Tape, `#a98bc4` (Lilac),
`#d98aa0` (Rose), `#7f9ccf` (Slate blue), Sawdust.

A light theme ("Daylight") inverts Soot/Sawdust and keeps accents; designed in
M5.

## Typography (terminal)

- Assume any monospace font; never require Nerd Fonts. Use only box-drawing
  (`─│┌┐└┘├┤`), block elements (`░▒▓█▀▄▌▐▖▗▘▙▚▛▜▝▞▟`), and plain ASCII.
- Bold for pane titles and focused items. No italics (too many terminals
  render them badly).
- Transport glyphs: `▶` play, `■` stop, `●` record, `⟲` loop. ASCII fallback:
  `>`, `[]`, `(o)`, `@`.

## UI conventions

- Focused pane: Rust border, bold title. Unfocused: Grain border.
- Status bar at bottom always shows the 5–6 most relevant keys for the
  focused pane.
- Recording state turns the top bar's `● REC` Red light and pulses at 1 Hz
  (disabled when `reduce_motion = true`).
- Numbers right-aligned, units always shown (`-6.0 dB`, `120 BPM`).

## README badge line

```
shed — a band in your terminal · Go · Bubble Tea
```
