package fx

import "math"

// ---- chorus ------------------------------------------------------------

// chorus is a stereo chorus: one modulated delay per side, the right LFO a
// quarter turn behind the left so the copies spread across the field.
type chorus struct {
	sr              float64
	bl, br          []float32
	w               int
	phase, inc      float64
	depth, mix      float64 // depth in samples
	base            float64 // centre delay in samples
	dry, wet, cross float64
}

const chorusMaxMs = 40

func init() {
	register(&Spec{Type: "chorus", Label: "Chorus", New: func(sr float64) Effect {
		n := int(sr*chorusMaxMs/1000) + 4
		return &chorus{sr: sr, bl: make([]float32, n), br: make([]float32, n)}
	}, Params: []Param{
		{Name: "rate", Label: "Rate", Unit: "Hz", Min: 0.05, Max: 5, Default: 0.6, Step: 0.05},
		{Name: "depth", Label: "Depth", Unit: "ms", Min: 0, Max: 10, Default: 3, Step: 0.25},
		{Name: "delay", Label: "Delay", Unit: "ms", Min: 2, Max: 25, Default: 8, Step: 0.5},
		{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: 0.5, Step: 0.05},
		{Name: "width", Label: "Width", Min: 0, Max: 1, Default: 0.7, Step: 0.05},
	}})
}

func (c *chorus) SetParams(v []float64) {
	c.inc = 2 * math.Pi * v[0] / c.sr
	c.depth = v[1] / 1000 * c.sr
	c.base = v[2] / 1000 * c.sr
	c.mix = v[3]
	// Keep the overall level about even as the mix goes up.
	c.dry, c.wet = 1-0.5*c.mix, 0.7*c.mix
	c.cross = 0.5 * (1 - v[4]) // width 0 sums the wet copies to mono
}
func (*chorus) SetTempo(float64) {}
func (c *chorus) Reset() {
	clear(c.bl)
	clear(c.br)
	c.w, c.phase = 0, 0
}

// tap reads buf d samples behind the write head, linearly interpolated.
func (c *chorus) tap(buf []float32, d float64) float64 {
	size := len(buf)
	pos := float64(c.w) - d
	for pos < 0 {
		pos += float64(size)
	}
	i := int(pos)
	f := pos - float64(i)
	a, b := buf[i%size], buf[(i+1)%size]
	return float64(a) + f*(float64(b)-float64(a))
}

func (c *chorus) Process(l, r []float32) {
	size := len(c.bl)
	limit := float64(size - 3)
	for i := range l {
		xl, xr := float64(l[i]), float64(r[i])
		c.bl[c.w], c.br[c.w] = l[i], r[i]
		dl := min(limit, max(1, c.base+c.depth*0.5*(1+math.Sin(c.phase))))
		dr := min(limit, max(1, c.base+c.depth*0.5*(1+math.Sin(c.phase+math.Pi/2))))
		wl, wr := c.tap(c.bl, dl), c.tap(c.br, dr)
		wl, wr = wl+c.cross*(wr-wl), wr+c.cross*(wl-wr)
		l[i] = float32(c.dry*xl + c.wet*wl)
		r[i] = float32(c.dry*xr + c.wet*wr)
		c.phase += c.inc
		if c.phase > 2*math.Pi {
			c.phase -= 2 * math.Pi
		}
		c.w++
		if c.w == size {
			c.w = 0
		}
	}
}

func (*chorus) Kind() string { return "chorus" }
