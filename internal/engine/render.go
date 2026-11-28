package engine

// Sink receives rendered audio.
type Sink func(l, r []float32) error

// RenderOptions controls an offline render.
type RenderOptions struct {
	Start, End int64   // ticks; End must be > Start
	MaxTail    float64 // seconds of release tail to render past End
	Block      int     // frames per block (default 256)
}

// RenderOffline plays song from Start to End through the same block path as
// live playback, then renders up to MaxTail seconds until silent. Looping is
// disabled for the render.
func RenderOffline(sr float64, song *Song, opt RenderOptions, sink Sink) error {
	if opt.Block <= 0 {
		opt.Block = 256
	}
	s := *song
	s.Loop = false
	e := New(sr, &s)
	start := s.Timing.TickToFrame(opt.Start)
	end := s.Timing.TickToFrame(opt.End)
	e.Locate(start)
	e.Play()
	l, r := make([]float32, opt.Block), make([]float32, opt.Block)
	for pos := start; pos < end; {
		n := int64(opt.Block)
		if end-pos < n {
			n = end - pos
		}
		e.Process(l[:n], r[:n])
		if err := sink(l[:n], r[:n]); err != nil {
			return err
		}
		pos += n
	}
	e.Stop()
	tail := int64(opt.MaxTail * sr)
	for done := int64(0); done < tail; done += int64(opt.Block) {
		e.Process(l, r)
		silent := true
		for i := range l {
			if abs32(l[i]) > 1e-5 || abs32(r[i]) > 1e-5 {
				silent = false
				break
			}
		}
		if silent {
			break
		}
		if err := sink(l, r); err != nil {
			return err
		}
	}
	return nil
}
