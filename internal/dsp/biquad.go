package dsp

import "math"

// Biquad is a direct-form-I second-order filter with RBJ cookbook designs.
type Biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

// Reset clears state.
func (q *Biquad) Reset() { q.x1, q.x2, q.y1, q.y2 = 0, 0, 0, 0 }

func (q *Biquad) set(b0, b1, b2, a0, a1, a2 float64) {
	q.b0, q.b1, q.b2, q.a1, q.a2 = b0/a0, b1/a0, b2/a0, a1/a0, a2/a0
}

// LowShelf sets a low shelf at f Hz with gain db.
func (q *Biquad) LowShelf(f, db, sr float64) {
	A := math.Pow(10, db/40)
	w := 2 * math.Pi * f / sr
	c, s := math.Cos(w), math.Sin(w)
	al := s / 2 * math.Sqrt2 // shelf slope 1
	sa := 2 * math.Sqrt(A) * al
	q.set(A*((A+1)-(A-1)*c+sa), 2*A*((A-1)-(A+1)*c), A*((A+1)-(A-1)*c-sa),
		(A+1)+(A-1)*c+sa, -2*((A-1)+(A+1)*c), (A+1)+(A-1)*c-sa)
}

// HighShelf sets a high shelf at f Hz with gain db.
func (q *Biquad) HighShelf(f, db, sr float64) {
	A := math.Pow(10, db/40)
	w := 2 * math.Pi * f / sr
	c, s := math.Cos(w), math.Sin(w)
	al := s / 2 * math.Sqrt2
	sa := 2 * math.Sqrt(A) * al
	q.set(A*((A+1)+(A-1)*c+sa), -2*A*((A-1)+(A+1)*c), A*((A+1)+(A-1)*c-sa),
		(A+1)-(A-1)*c+sa, 2*((A-1)-(A+1)*c), (A+1)-(A-1)*c-sa)
}

// Peak sets a bell at f Hz with gain db and quality qf.
func (q *Biquad) Peak(f, db, qf, sr float64) {
	A := math.Pow(10, db/40)
	w := 2 * math.Pi * f / sr
	c, s := math.Cos(w), math.Sin(w)
	al := s / (2 * qf)
	q.set(1+al*A, -2*c, 1-al*A, 1+al/A, -2*c, 1-al/A)
}

// Process filters one sample.
func (q *Biquad) Process(x float64) float64 {
	y := q.b0*x + q.b1*q.x1 + q.b2*q.x2 - q.a1*q.y1 - q.a2*q.y2
	q.x2, q.x1, q.y2, q.y1 = q.x1, x, q.y1, y
	return y
}
