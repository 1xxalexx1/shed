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

Status: pre-alpha, milestone M1 ("Beep"). Synth tracks, an arrange view, a
piano roll, save/load, and WAV export work. Drums, mixer, and effects are next.

```sh
go build ./cmd/shed
./shed new demo                  # starter song: bass + keys, Am-F-C-G
./shed demo.shed                 # open it
./shed render demo.shed -o demo.wav   # headless export
```

Building needs a C compiler (audio goes through miniaudio via cgo) and, on
Linux, the ALSA headers (`libasound2-dev`).

### Keys

| Where       | Keys |
|-------------|------|
| Anywhere    | `space` play/stop · `0` back to start · `L` loop on/off · `tab` switch pane · `ctrl+s` save · `:` command · `q` quit |
| Tracks      | `j`/`k` select · `h`/`l` scroll · `-`/`=` zoom · `m`/`s` mute/solo · `e` edit |
| Piano roll  | `hjkl` cursor · `enter` add/remove note · `x` delete · `,`/`.` shorter/longer · `[`/`]` velocity · `HJKL` move note · `-`/`=` grid · `esc` back |

Commands: `:w`, `:q`, `:q!`, `:wq`, `:bpm 96`, `:loop 1 5`, `:export out.wav`.

- [Specification](docs/SPEC.md)
- [Branding](docs/BRANDING.md)
