package fx

// Freeverb-style reverb: 8 parallel damped combs and 4 series allpasses per
// channel, with the right channel's delays spread slightly for width.

var (
	combTuning    = [8]int{1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617}
	allpassTuning = [4]int{556, 441, 341, 225}
)

const stereoSpread = 23

type comb struct {
	buf   []float32
	i     int
	store float64
}

func (c *comb) process(x, fb, damp float64) float64 {
	y := float64(c.buf[c.i])
	c.store = y*(1-damp) + c.store*damp
	c.buf[c.i] = float32(x + c.store*fb)
	c.i++
	if c.i == len(c.buf) {
		c.i = 0
	}
	return y
}

type allpass struct {
	buf []float32
	i   int
}

func (a *allpass) process(x float64) float64 {
	b := float64(a.buf[a.i])
	a.buf[a.i] = float32(x + b*0.5)
	a.i++
	if a.i == len(a.buf) {
		a.i = 0
	}
	return b - x
}

type reverb struct {
	combs    [2][8]comb
	aps      [2][4]allpass
	room     float64
	damp     float64
	mix      float64
	width    float64
	predelay []float32
	pdN, pdW int
}

func init() {
	register(&Spec{Type: "reverb", Label: "Reverb", New: newReverb, Params: []Param{
		{Name: "size", Label: "Room size", Min: 0, Max: 1, Default: 0.6, Step: 0.05},
		{Name: "damping", Label: "Damping", Min: 0, Max: 1, Default: 0.5, Step: 0.05},
		{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: 0.25, Step: 0.05},
		{Name: "width", Label: "Width", Min: 0, Max: 1, Default: 1, Step: 0.05},
		{Name: "predelay", Label: "Pre-delay", Unit: "ms", Min: 0, Max: 200, Default: 10, Step: 5},
	}})
}

func newReverb(sr float64) Effect {
	scale := sr / 44100
	r := &reverb{predelay: make([]float32, int(0.2*sr)+1)}
	for ch := 0; ch < 2; ch++ {
		sp := ch * stereoSpread
		for i, t := range combTuning {
			r.combs[ch][i].buf = make([]float32, int(float64(t+sp)*scale))
		}
		for i, t := range allpassTuning {
			r.aps[ch][i].buf = make([]float32, int(float64(t+sp)*scale))
		}
	}
	return r
}

func (r *reverb) SetParams(v []float64) {
	r.room = 0.7 + 0.28*v[0]
	r.damp = 0.4 * v[1]
	r.mix, r.width = v[2], v[3]
	r.pdN = min(int(v[4]/1000*float64(len(r.predelay)-1)/0.2), len(r.predelay)-1)
}
func (r *reverb) SetTempo(float64) {}
func (r *reverb) Reset() {
	for ch := 0; ch < 2; ch++ {
		for i := range r.combs[ch] {
			clear(r.combs[ch][i].buf)
			r.combs[ch][i].store = 0
		}
		for i := range r.aps[ch] {
			clear(r.aps[ch][i].buf)
		}
	}
	clear(r.predelay)
}

func (r *reverb) Process(l, rr []float32) {
	const gain = 0.015
	w1 := r.width/2 + 0.5
	w2 := (1 - r.width) / 2
	size := len(r.predelay)
	for i := range l {
		in := float64(l[i]+rr[i]) * gain
		// Pre-delay.
		r.predelay[r.pdW] = float32(in)
		rd := r.pdW - r.pdN
		if rd < 0 {
			rd += size
		}
		in = float64(r.predelay[rd])
		r.pdW++
		if r.pdW == size {
			r.pdW = 0
		}
		var out [2]float64
		for ch := 0; ch < 2; ch++ {
			var s float64
			for c := range r.combs[ch] {
				s += r.combs[ch][c].process(in, r.room, r.damp)
			}
			for a := range r.aps[ch] {
				s = r.aps[ch][a].process(s)
			}
			out[ch] = s
		}
		wl := out[0]*w1 + out[1]*w2
		wr := out[1]*w1 + out[0]*w2
		l[i] = float32(float64(l[i]) + r.mix*wl)
		rr[i] = float32(float64(rr[i]) + r.mix*wr)
	}
}

func (*reverb) Kind() string { return "reverb" }
