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

Status: pre-alpha. The engine, project files, and headless render work; the
terminal UI has an arrange view with transport, mute/solo, loop, and meters;
editing comes next.

```sh
go build ./cmd/shed
./shed new demo                  # starter song: bass + keys, Am-F-C-G
./shed render demo.shed -o demo.wav
./shed demo.shed                 # open it: space plays, q quits
```

- [Specification](docs/SPEC.md)
- [Branding](docs/BRANDING.md)

## Planned usage

```sh
shed new my-song          # create my-song.shed/
shed my-song.shed         # open it
shed render my-song.shed -o out.wav   # headless export
```
