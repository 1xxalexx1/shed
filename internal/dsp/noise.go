package dsp

// Noise is a deterministic white-noise source (xorshift32), so renders that
// use it are reproducible.
type Noise struct{ s uint32 }

// NewNoise returns a noise source with a non-zero seed.
func NewNoise(seed uint32) Noise {
	if seed == 0 {
		seed = 0x9e3779b9
	}
	return Noise{s: seed}
}

// Next returns a sample in [-1, 1).
func (n *Noise) Next() float64 {
	if n.s == 0 {
		n.s = 0x9e3779b9
	}
	x := n.s
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	n.s = x
	return float64(int32(x)) / 2147483648.0
}
