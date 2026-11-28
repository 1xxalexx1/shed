package fx

import (
	"math"

	"github.com/1xxalexx1/shed/internal/dsp"
)

func dbg(db float64) float64 { return math.Pow(10, db/20) }

// ---- drive -------------------------------------------------------------

type drive struct{ in, out, mix float64 }

func init() {
	register(&Spec{Type: "drive", Label: "Drive", New: func(float64) Effect { return &drive{} }, Params: []Param{
		{Name: "drive", Label: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 12, Step: 1},
		{Name: "output", Label: "Output", Unit: "dB", Min: -24, Max: 6, Default: -6, Step: 0.5},
		{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: 1, Step: 0.05},
	}})
}

func (d *drive) SetParams(v []float64) { d.in, d.out, d.mix = dbg(v[0]), dbg(v[1]), v[2] }
func (d *drive) SetTempo(float64)      {}
func (d *drive) Reset()                {}
func (d *drive) Process(l, r []float32) {
	for i := range l {
		for _, p := range [2]*float32{&l[i], &r[i]} {
			x := float64(*p)
			y := math.Tanh(x*d.in) * d.out
			*p = float32(x + d.mix*(y-x))
		}
	}
}

// ---- filter ------------------------------------------------------------

type filter struct {
	sr                    float64
	fl, fr                dsp.SVF
	cut, res, rate, depth float64
	phase                 float64
}

func init() {
	register(&Spec{Type: "filter", Label: "Filter", New: func(sr float64) Effect { return &filter{sr: sr} }, Params: []Param{
		{Name: "mode", Label: "Mode", Min: 0, Max: 2, Default: 0, Step: 1, Choices: []string{"low-pass", "high-pass", "band-pass"}},
		{Name: "cutoff", Label: "Cutoff", Unit: "Hz", Min: 20, Max: 20000, Default: 2000, Step: 10},
		{Name: "resonance", Label: "Resonance", Min: 0, Max: 0.95, Default: 0.2, Step: 0.05},
		{Name: "lfo_rate", Label: "LFO rate", Unit: "Hz", Min: 0, Max: 20, Default: 0, Step: 0.1},
		{Name: "lfo_depth", Label: "LFO depth", Unit: "oct", Min: 0, Max: 4, Default: 0, Step: 0.1},
	}})
}

func (f *filter) SetParams(v []float64) {
	m := dsp.FilterMode(int(v[0] + 0.5))
	f.fl.Mode, f.fr.Mode = m, m
	f.cut, f.res, f.rate, f.depth = v[1], v[2], v[3], v[4]
}
func (f *filter) SetTempo(float64) {}
func (f *filter) Reset()           { f.fl.Reset(); f.fr.Reset(); f.phase = 0 }
func (f *filter) Process(l, r []float32) {
	for i := range l {
		c := f.cut
		if f.depth > 0 && f.rate > 0 {
			c *= math.Exp2(f.depth * math.Sin(2*math.Pi*f.phase))
			f.phase += f.rate / f.sr
			if f.phase >= 1 {
				f.phase--
			}
		}
		l[i] = float32(f.fl.Process(float64(l[i]), c, f.res, f.sr))
		r[i] = float32(f.fr.Process(float64(r[i]), c, f.res, f.sr))
	}
}

// ---- eq3 ---------------------------------------------------------------

type eq3 struct {
	sr          float64
	lo, mid, hi [2]dsp.Biquad
}

func init() {
	register(&Spec{Type: "eq3", Label: "EQ", New: func(sr float64) Effect { return &eq3{sr: sr} }, Params: []Param{
		{Name: "low", Label: "Low (200 Hz)", Unit: "dB", Min: -15, Max: 15, Default: 0, Step: 0.5},
		{Name: "mid", Label: "Mid", Unit: "dB", Min: -15, Max: 15, Default: 0, Step: 0.5},
		{Name: "mid_freq", Label: "Mid freq", Unit: "Hz", Min: 200, Max: 8000, Default: 1000, Step: 50},
		{Name: "high", Label: "High (5 kHz)", Unit: "dB", Min: -15, Max: 15, Default: 0, Step: 0.5},
	}})
}

func (e *eq3) SetParams(v []float64) {
	for c := 0; c < 2; c++ {
		e.lo[c].LowShelf(200, v[0], e.sr)
		e.mid[c].Peak(v[2], v[1], 0.9, e.sr)
		e.hi[c].HighShelf(5000, v[3], e.sr)
	}
}
func (e *eq3) SetTempo(float64) {}
func (e *eq3) Reset() {
	for c := 0; c < 2; c++ {
		e.lo[c].Reset()
		e.mid[c].Reset()
		e.hi[c].Reset()
	}
}
func (e *eq3) Process(l, r []float32) {
	for i := range l {
		x := float64(l[i])
		l[i] = float32(e.hi[0].Process(e.mid[0].Process(e.lo[0].Process(x))))
		x = float64(r[i])
		r[i] = float32(e.hi[1].Process(e.mid[1].Process(e.lo[1].Process(x))))
	}
}

// ---- comp --------------------------------------------------------------

type comp struct {
	sr                          float64
	thresh, ratio, att, rel, mk float64
	env                         float64 // peak detector, linear
	gr                          float64 // current gain reduction, dB
}

func init() {
	register(&Spec{Type: "comp", Label: "Compressor", New: func(sr float64) Effect { return &comp{sr: sr} }, Params: []Param{
		{Name: "threshold", Label: "Threshold", Unit: "dB", Min: -48, Max: 0, Default: -18, Step: 1},
		{Name: "ratio", Label: "Ratio", Unit: ":1", Min: 1, Max: 20, Default: 4, Step: 0.5},
		{Name: "attack", Label: "Attack", Unit: "ms", Min: 0.1, Max: 100, Default: 10, Step: 0.5},
		{Name: "release", Label: "Release", Unit: "ms", Min: 10, Max: 1000, Default: 120, Step: 10},
		{Name: "makeup", Label: "Makeup", Unit: "dB", Min: 0, Max: 24, Default: 4, Step: 0.5},
	}})
}

func (c *comp) SetParams(v []float64) {
	c.thresh, c.ratio, c.mk = v[0], v[1], dbg(v[4])
	c.att = math.Exp(-1 / (v[2] / 1000 * c.sr))
	c.rel = math.Exp(-1 / (v[3] / 1000 * c.sr))
}
func (c *comp) SetTempo(float64) {}
func (c *comp) Reset()           { c.env, c.gr = 0, 0 }
func (c *comp) Process(l, r []float32) {
	for i := range l {
		pk := math.Max(math.Abs(float64(l[i])), math.Abs(float64(r[i])))
		k := c.rel
		if pk > c.env {
			k = c.att
		}
		c.env = pk + k*(c.env-pk)
		g := 1.0
		if c.env > 1e-6 {
			over := 20*math.Log10(c.env) - c.thresh
			if over > 0 {
				c.gr = over * (1 - 1/c.ratio)
				g = dbg(-c.gr)
			} else {
				c.gr = 0
			}
		}
		g *= c.mk
		l[i] = float32(float64(l[i]) * g)
		r[i] = float32(float64(r[i]) * g)
	}
}

// ---- delay -------------------------------------------------------------

const maxDelaySecs = 4

type delay struct {
	sr                  float64
	bl, br              []float32
	w                   int
	beats, fb, mix, bpm float64
	tone                float64 // one-pole LP coefficient on the feedback path
	pl, pr              float64
	n                   int // delay in samples
	pingpong            bool
}

func init() {
	register(&Spec{Type: "delay", Label: "Delay", New: func(sr float64) Effect {
		n := int(sr * maxDelaySecs)
		return &delay{sr: sr, bl: make([]float32, n), br: make([]float32, n), bpm: 120}
	}, Params: []Param{
		{Name: "time", Label: "Time", Unit: "beats", Min: 0.125, Max: 4, Default: 0.75, Step: 0.125},
		{Name: "feedback", Label: "Feedback", Min: 0, Max: 0.95, Default: 0.35, Step: 0.05},
		{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: 0.25, Step: 0.05},
		{Name: "tone", Label: "Tone", Unit: "Hz", Min: 500, Max: 16000, Default: 5000, Step: 100},
		{Name: "pingpong", Label: "Ping-pong", Min: 0, Max: 1, Default: 0, Step: 1, Choices: []string{"off", "on"}},
	}})
}

func (d *delay) retime() {
	n := int(d.beats * 60 / d.bpm * d.sr)
	d.n = min(max(n, 1), len(d.bl)-1)
}
func (d *delay) SetParams(v []float64) {
	d.beats, d.fb, d.mix = v[0], v[1], v[2]
	d.tone = math.Exp(-2 * math.Pi * v[3] / d.sr)
	d.pingpong = v[4] > 0.5
	d.retime()
}
func (d *delay) SetTempo(bpm float64) {
	if bpm > 0 {
		d.bpm = bpm
		d.retime()
	}
}
func (d *delay) Reset() {
	clear(d.bl)
	clear(d.br)
	d.pl, d.pr = 0, 0
}
func (d *delay) Process(l, r []float32) {
	size := len(d.bl)
	for i := range l {
		rd := d.w - d.n
		if rd < 0 {
			rd += size
		}
		yl, yr := float64(d.bl[rd]), float64(d.br[rd])
		// Damp the repeats.
		d.pl = yl + d.tone*(d.pl-yl)
		d.pr = yr + d.tone*(d.pr-yr)
		xl, xr := float64(l[i]), float64(r[i])
		if d.pingpong {
			d.bl[d.w] = float32((xl+xr)*0.5 + d.fb*d.pr)
			d.br[d.w] = float32(d.fb * d.pl)
		} else {
			d.bl[d.w] = float32(xl + d.fb*d.pl)
			d.br[d.w] = float32(xr + d.fb*d.pr)
		}
		d.w++
		if d.w == size {
			d.w = 0
		}
		// Dry stays at full level; repeats are added on top.
		l[i] = float32(xl + d.mix*yl)
		r[i] = float32(xr + d.mix*yr)
	}
}

func (*drive) Kind() string { return "drive" }

func (*filter) Kind() string { return "filter" }

func (*eq3) Kind() string { return "eq3" }

func (*comp) Kind() string { return "comp" }

func (*delay) Kind() string { return "delay" }
