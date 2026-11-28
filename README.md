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

Status: pre-alpha. Nothing to run yet; see the spec.

- [Specification](docs/SPEC.md)
- [Branding](docs/BRANDING.md)

## Planned usage

```sh
shed new my-song          # create my-song.shed/
shed my-song.shed         # open it
shed render my-song.shed -o out.wav   # headless export
```
