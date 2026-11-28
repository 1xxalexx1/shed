package inst

import (
	"math"
	"math/cmplx"
	"sync"
)

// Wavetable geometry. Every table has wtFrames single-cycle frames of
// wtSize samples, each stored at wtMips band limits (512, 256, ... 2
// harmonics) so the oscillator can pick one that does not alias.
const (
	wtSize   = 1024
	wtFrames = 32
	wtMips   = 9
	wtStride = wtSize + 1 // one guard sample for interpolation
)

// Wavetable is an immutable, band-limited table.
type Wavetable struct {
	Name string
	data []float32 // [frame][mip][wtStride]
}

func (w *Wavetable) row(frame, mip int) []float32 {
	o := (frame*wtMips + mip) * wtStride
	return w.data[o : o+wtStride]
}

// Frame returns frame f (0..wtFrames-1) at full bandwidth, for display.
func (w *Wavetable) Frame(f int) []float32 { return w.row(f, 0)[:wtSize] }

// WavetableNames lists the built-in tables in index order.
var WavetableNames = []string{"basic", "pulse", "harmonics", "vowel", "sync", "fold", "steps", "organ"}

var (
	tablesOnce sync.Once
	tables     []*Wavetable
)

// Wavetables returns the built-in tables, generating them on first use
// (a few milliseconds). Call it off the audio thread.
func Wavetables() []*Wavetable {
	tablesOnce.Do(func() {
		gens := []func(t float64, x []float64) bool{genBasic, genPulse, genHarmonics, genVowel, genSync, genFold, genSteps, genOrgan}
		for i, g := range gens {
			tables = append(tables, buildTable(WavetableNames[i], g))
		}
	})
	return tables
}

// Each generator fills x (len wtSize) with one cycle for morph position t
// in [0, 1]. It returns true if it filled a spectrum instead: x[h] is then
// the sine amplitude of harmonic h.
func genBasic(t float64, x []float64) bool {
	// sine -> triangle -> saw -> square, crossfaded by spectrum.
	seg := t * 3
	k := math.Min(math.Floor(seg), 2)
	f := seg - k
	for h := 1; h < wtSize/2; h++ {
		fh := float64(h)
		sine := 0.0
		if h == 1 {
			sine = 1
		}
		tri := 0.0
		if h%2 == 1 {
			tri = 8 / (math.Pi * math.Pi * fh * fh)
			if (h/2)%2 == 1 {
				tri = -tri
			}
		}
		saw := 2 / (math.Pi * fh)
		sq := 0.0
		if h%2 == 1 {
			sq = 4 / (math.Pi * fh)
		}
		a := [4]float64{sine, tri, saw, sq}
		x[h] = a[int(k)]*(1-f) + a[int(k)+1]*f
	}
	return true
}

func genPulse(t float64, x []float64) bool {
	w := 0.5 - 0.47*t
	for i := range x {
		if float64(i)/wtSize < w {
			x[i] = 1
		} else {
			x[i] = -1
		}
	}
	return false
}

func genHarmonics(t float64, x []float64) bool {
	// Harmonics fade in one by one, up to 32.
	n := 1 + t*31
	for h := 1; h <= 32; h++ {
		a := math.Min(1, math.Max(0, n-float64(h)+1))
		x[h] = a / math.Sqrt(float64(h))
	}
	return true
}

func genVowel(t float64, x []float64) bool {
	// A saw-like source through two formant peaks gliding a-e-i-o-u.
	f1s := []float64{800, 400, 300, 450, 350}
	f2s := []float64{1200, 2000, 2300, 800, 650}
	seg := t * 4
	k := int(math.Min(math.Floor(seg), 3))
	f := seg - float64(k)
	f1 := f1s[k]*(1-f) + f1s[k+1]*f
	f2 := f2s[k]*(1-f) + f2s[k+1]*f
	const base = 110.0 // formants are placed as if the note were A2
	for h := 1; h < wtSize/2; h++ {
		hz := base * float64(h)
		g := 1/(1+math.Pow((hz-f1)/90, 2)) + 0.7/(1+math.Pow((hz-f2)/120, 2))
		x[h] = g / float64(h) * 4
	}
	return true
}

func genSync(t float64, x []float64) bool {
	r := 1 + t*7 // slave/master ratio
	for i := range x {
		ph := float64(i) / wtSize * r
		x[i] = 2*(ph-math.Floor(ph)) - 1
	}
	return false
}

func genFold(t float64, x []float64) bool {
	g := 1 + t*7
	for i := range x {
		v := g * math.Sin(2*math.Pi*float64(i)/wtSize)
		x[i] = math.Sin(v * math.Pi / 2) // sine folding
	}
	return false
}

func genSteps(t float64, x []float64) bool {
	// A sine quantised to fewer and fewer levels: smooth to 8-bit to blocky.
	levels := math.Exp2(6 - t*5)
	for i := range x {
		v := math.Sin(2 * math.Pi * float64(i) / wtSize)
		x[i] = math.Round(v*levels) / levels
	}
	return false
}

func genOrgan(t float64, x []float64) bool {
	// Drawbar registrations: 8' alone, then adding 16', 4', 2 2/3', 2', 1'.
	type bar struct {
		h     int
		start float64
	}
	bars := []bar{{1, -1}, {2, 0}, {3, 0.2}, {4, 0.4}, {6, 0.6}, {8, 0.8}}
	for _, b := range bars {
		x[b.h] = math.Min(1, math.Max(0, (t-b.start)*5)) / math.Sqrt(float64(b.h))
	}
	return true
}

func buildTable(name string, gen func(float64, []float64) bool) *Wavetable {
	w := &Wavetable{Name: name, data: make([]float32, wtFrames*wtMips*wtStride)}
	x := make([]float64, wtSize)
	spec := make([]complex128, wtSize)
	buf := make([]complex128, wtSize)
	for f := 0; f < wtFrames; f++ {
		for i := range x {
			x[i] = 0
		}
		t := float64(f) / (wtFrames - 1)
		if gen(t, x) {
			for i := range spec {
				spec[i] = 0
			}
			for h := 1; h < wtSize/2; h++ {
				// sin(2πhn/N) has X[h] = -iN/2, X[N-h] = +iN/2.
				spec[h] = complex(0, -x[h]*wtSize/2)
				spec[wtSize-h] = complex(0, x[h]*wtSize/2)
			}
		} else {
			for i, v := range x {
				spec[i] = complex(v, 0)
			}
			fft(spec, false)
		}
		spec[0] = 0 // no DC
		var scale float64
		for mip := 0; mip < wtMips; mip++ {
			limit := (wtSize / 2) >> mip // highest harmonic kept
			for i := range buf {
				h := i
				if h > wtSize/2 {
					h = wtSize - i
				}
				if h <= limit && !(h == wtSize/2 && limit < wtSize/2) {
					buf[i] = spec[i]
				} else {
					buf[i] = 0
				}
			}
			fft(buf, true)
			if mip == 0 {
				pk := 0.0
				for _, v := range buf {
					pk = math.Max(pk, math.Abs(real(v)))
				}
				scale = 1
				if pk > 1e-9 {
					scale = 1 / pk
				}
			}
			row := w.row(f, mip)
			for i := 0; i < wtSize; i++ {
				row[i] = float32(real(buf[i]) * scale)
			}
			row[wtSize] = row[0]
		}
	}
	return w
}

// fft is an in-place radix-2 FFT; inverse includes the 1/N scale.
func fft(a []complex128, inverse bool) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	sign := -1.0
	if inverse {
		sign = 1
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, sign*2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := a[start+k], a[start+k+size/2]*wk
				a[start+k], a[start+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
	if inverse {
		for i := range a {
			a[i] /= complex(float64(n), 0)
		}
	}
}
