```
     _              _
 ___| |__   ___  __| |
/ __| '_ \ / _ \/ _` |
\__ \ | | |  __/ (_| |
|___/_| |_|\___|\__,_|
```

**A band in your terminal.**

`shed` is a small, keyboard-driven DAW for the terminal, written in Go.
Tracks, built-in synths, a drum grid, a piano roll, a mixer, and WAV export —
GarageBand's sketch-a-song-fast loop, without leaving the shell.

Status: pre-alpha, milestone M2 ("Beat"). Synth and drum tracks, clip editing,
a piano roll, a drum grid, save/load, and WAV export work. Mixer and effects
are next.

```sh
go build -o shed ./cmd/shed
./shed                # opens the app with a starter song; :w to save it
./shed my-song        # opens my-song.shed, or starts it if it doesn't exist
```

Everything happens inside the app. For scripts and SSH there's also a
headless export: `./shed render my-song.shed -o out.wav`.

Building needs Go 1.24+ and a C compiler (audio goes through miniaudio via
cgo). No audio dev headers are needed: miniaudio loads PipeWire, PulseAudio,
or ALSA at runtime. Build on the machine you'll run it on; cgo makes
cross-compiling awkward.

### Keys

| Where       | Keys |
|-------------|------|
| Anywhere    | `space` play/stop · `0` back to start · `g` play from cursor · `o` loop on/off · `tab` switch pane · `ctrl+s` save · `:` command · `q` quit |
| Tracks      | `j`/`k` track · `h`/`l` cursor · `H`/`L` by bar · `-`/`=` zoom · `m`/`s` mute/solo · `enter` edit clip |
| Clips       | `n` new · `d` duplicate · `x` delete · `t` split · `,`/`.` shorter/longer · `<`/`>` move · `u` make unique · `[`/`]` loop start/end |
| Piano roll  | `hjkl` cursor · `enter` add/remove note · `x` delete · `,`/`.` shorter/longer · `[`/`]` velocity · `HJKL` move note · `-`/`=` grid · `esc` back |
| Drum grid   | `hjkl` cursor · `enter` toggle step · `[`/`]` velocity · `{`/`}` swing · `,`/`.` fewer/more steps · `M` mute row · `esc` back |

Commands: `:w`, `:q`, `:q!`, `:wq`, `:bpm 96`, `:loop 1 5`, `:export out.wav`,
`:track add synth|drums [name]`, `:track rm`, `:track rename NAME`.

Clips that share a pattern stay linked: edit one and every copy changes. Press
`u` on a clip to give it its own pattern.

- [Specification](docs/SPEC.md)
- [Branding](docs/BRANDING.md)
