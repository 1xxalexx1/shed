package ui

import (
	"fmt"
	"math"

	"github.com/1xxalexx1/shed/internal/engine"
	"github.com/1xxalexx1/shed/internal/project"
)

var waveGlyphs = []rune(" ▁▂▃▄▅▆▇█")

// waveCell draws the loudness of audio clip cl over one arrange cell
// starting at tick, as a block glyph.
func (m *Model) waveCell(cl project.Clip, tick int64) string {
	s := m.proj.Samples[cl.Audio]
	if s == nil || s.Rate <= 0 {
		return "?"
	}
	secs := func(t int64) float64 { return float64(t-cl.Start+cl.Offset) * 60 / (m.proj.BPM * 960) }
	a := int(secs(tick) * s.Rate)
	b := int(secs(tick+m.zoom) * s.Rate)
	a, b = max(a, 0), min(b, len(s.L))
	var pk float32
	for i := a; i < b; i += 64 { // every 64th sample is plenty for a glyph
		pk = max(pk, abs32(s.L[i]), abs32(s.R[i]))
	}
	if pk <= 0 {
		return " "
	}
	// -48..0 dBFS onto the glyphs.
	db := 20 * math.Log10(float64(pk))
	i := int(math.Round((db + 48) / 48 * float64(len(waveGlyphs)-1)))
	return string(waveGlyphs[min(len(waveGlyphs)-1, max(1, i))])
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// kindOf groups tracks by what their clips hold, for moving clips.
func kindOf(t *project.Track) string {
	switch t.Type {
	case "drums", "audio":
		return t.Type
	}
	return "melodic"
}

// placeAudio imports a WAV and drops it on the selected audio track at the
// arrange cursor's bar.
func (m *Model) placeAudio(path string) {
	ti := m.sel
	rel, err := m.proj.ImportSample(m.dir, expandHome(path))
	if err != nil {
		m.status = "Couldn't load audio: " + err.Error()
		return
	}
	n := m.proj.SampleTicks(rel)
	start := m.acur / m.bar() * m.bar()
	if n <= 0 || !m.fits(ti, start, n, -1) {
		m.status = "No room for the clip at the cursor: move it to an empty spot."
		return
	}
	t := &m.proj.Tracks[ti]
	t.Clips = append(t.Clips, project.Clip{Start: start, Length: n, Audio: rel})
	m.dirty = true
	m.trackChanged(ti)
	m.status = fmt.Sprintf("Placed %s at bar %d.", rel, start/m.bar()+1)
}

// sendAudio hands track i's audio clips to the engine.
func (m *Model) sendAudio(i int) {
	if i >= len(m.song.Tracks) {
		return
	}
	ac, tr := m.proj.AudioClips(i), m.song.Tracks[i]
	m.send(func(e *engine.Engine) { e.SetAudio(tr, ac) })
}
