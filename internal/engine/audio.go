package engine

// AudioClip is a recorded or imported sample placed on the timeline. Times
// are in ticks, so clips stay on the bar grid when the tempo changes (the
// audio itself is not stretched).
type AudioClip struct {
	Start, Len int64 // ticks
	Offset     int64 // ticks into the audio
	L, R       []float32
	Rate       float64
}

// edgeFade is the fade at clip edges, in seconds, so cuts don't click.
const edgeFade = 0.002

// SetAudio replaces a track's audio clips. Audio thread only.
func (e *Engine) SetAudio(t *Track, clips []AudioClip) { t.Audio = clips }

// renderAudio adds the track's audio clips for song frames [e.pos,
// e.pos+cnt) into t.bl/br[off:off+cnt].
func (e *Engine) renderAudio(t *Track, off, cnt int) {
	if len(t.Audio) == 0 {
		return
	}
	tm := e.song.Timing
	end := e.pos + int64(cnt)
	fade := edgeFade * e.sr
	for ci := range t.Audio {
		c := &t.Audio[ci]
		n := len(c.L)
		if n < 2 || c.Rate <= 0 {
			continue
		}
		cs, ce := tm.TickToFrame(c.Start), tm.TickToFrame(c.Start+c.Len)
		a, b := max(e.pos, cs), min(end, ce)
		if a >= b {
			continue
		}
		step := c.Rate / e.sr
		offF := float64(c.Offset) * tm.FramesPerTick()
		for f := a; f < b; f++ {
			src := (float64(f-cs) + offF) * step
			j := int(src)
			if j >= n-1 {
				break
			}
			fr := float32(src - float64(j))
			g := float32(1)
			if d := float64(f - cs); d < fade {
				g = float32(d / fade)
			}
			if d := float64(ce - f); d < fade {
				g = min(g, float32(d/fade))
			}
			k := off + int(f-e.pos)
			t.bl[k] += (c.L[j] + fr*(c.L[j+1]-c.L[j])) * g
			t.br[k] += (c.R[j] + fr*(c.R[j+1]-c.R[j])) * g
		}
	}
}
