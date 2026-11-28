package device

import (
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/1xxalexx1/shed/internal/wav"
)

// ring is a single-producer single-consumer float32 queue. The capture
// callback pushes, the writer goroutine pops; neither blocks.
type ring struct {
	buf        []float32
	mask       uint64
	head, tail atomic.Uint64 // head: next write, tail: next read
}

func newRing(pow2 int) *ring { return &ring{buf: make([]float32, pow2), mask: uint64(pow2 - 1)} }

// push writes as much of v as fits and returns how many it wrote.
func (r *ring) push(v []float32) int {
	h, t := r.head.Load(), r.tail.Load()
	n := min(len(v), len(r.buf)-int(h-t))
	for i := 0; i < n; i++ {
		r.buf[(h+uint64(i))&r.mask] = v[i]
	}
	r.head.Store(h + uint64(n))
	return n
}

// pop reads up to len(dst) values.
func (r *ring) pop(dst []float32) int {
	h, t := r.head.Load(), r.tail.Load()
	n := min(len(dst), int(h-t))
	for i := 0; i < n; i++ {
		dst[i] = r.buf[(t+uint64(i))&r.mask]
	}
	r.tail.Store(t + uint64(n))
	return n
}

// Recording captures the default input device into a WAV file.
type Recording struct {
	ctx     *malgo.AllocatedContext
	dev     *malgo.Device
	rb      *ring
	f       *os.File
	enc     *wav.Encoder
	frames  int64
	dropped atomic.Int64
	level   atomic.Uint32 // peak since last Level call, float32 bits
	stop    chan struct{}
	done    sync.WaitGroup
	werr    error
}

// StartRecording opens the default capture device at cfg.SampleRate and
// writes stereo 24-bit audio to path until Stop. A mono input is
// duplicated to both channels.
func StartRecording(path string, cfg Config) (*Recording, error) {
	if cfg.SampleRate == 0 {
		cfg.SampleRate = 48000
	}
	var backends []malgo.Backend
	if cfg.Null {
		backends = []malgo.Backend{malgo.BackendNull}
	}
	ctx, err := malgo.InitContext(backends, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("couldn't start the audio system: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	enc, err := wav.NewEncoder(f, cfg.SampleRate, wav.PCM24)
	if err != nil {
		f.Close()
		ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	// 2^21 floats: ~20 s of stereo at 48 kHz of slack for a stalled disk.
	r := &Recording{ctx: ctx, rb: newRing(1 << 21), f: f, enc: enc, stop: make(chan struct{})}
	dc := malgo.DefaultDeviceConfig(malgo.Capture)
	dc.Capture.Format = malgo.FormatF32
	dc.Capture.Channels = 2
	dc.SampleRate = uint32(cfg.SampleRate)
	dev, err := malgo.InitDevice(ctx.Context, dc, malgo.DeviceCallbacks{Data: r.callback})
	if err != nil {
		r.cleanup()
		os.Remove(path)
		return nil, fmt.Errorf("couldn't open the input device: %w. Check that a microphone or interface is connected", err)
	}
	r.dev = dev
	r.done.Add(1)
	go r.writer()
	if err := dev.Start(); err != nil {
		r.Stop()
		os.Remove(path)
		return nil, fmt.Errorf("couldn't start the input device: %w", err)
	}
	return r, nil
}

// callback runs on the capture thread: copy into the ring, note the level.
func (r *Recording) callback(_, in []byte, frames uint32) {
	n := int(frames) * 2
	if n == 0 || len(in) < n*4 {
		return
	}
	buf := unsafe.Slice((*float32)(unsafe.Pointer(&in[0])), n)
	var pk float32
	for _, v := range buf {
		pk = max(pk, float32(math.Abs(float64(v))))
	}
	for {
		old := r.level.Load()
		if pk <= math.Float32frombits(old) || r.level.CompareAndSwap(old, math.Float32bits(pk)) {
			break
		}
	}
	if w := r.rb.push(buf); w < n {
		r.dropped.Add(int64(n-w) / 2)
	}
}

func (r *Recording) writer() {
	defer r.done.Done()
	inter := make([]float32, 8192)
	l, rr := make([]float32, 4096), make([]float32, 4096)
	flush := func() {
		for {
			n := r.rb.pop(inter) &^ 1
			if n == 0 {
				return
			}
			fr := n / 2
			for i := 0; i < fr; i++ {
				l[i], rr[i] = inter[2*i], inter[2*i+1]
			}
			if err := r.enc.Write(l[:fr], rr[:fr]); err != nil && r.werr == nil {
				r.werr = err
			}
			r.frames += int64(fr)
		}
	}
	tk := time.NewTicker(10 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-r.stop:
			flush()
			return
		case <-tk.C:
			flush()
		}
	}
}

// Level returns the input peak since the last call (safe from any goroutine).
func (r *Recording) Level() float32 { return math.Float32frombits(r.level.Swap(0)) }

// Stop ends the recording, finishes the file and reports frames written
// and frames dropped because the disk could not keep up.
func (r *Recording) Stop() (frames, dropped int64, err error) {
	if r.dev != nil {
		r.dev.Uninit() // stops the callback before the final flush
		r.dev = nil
	}
	close(r.stop)
	r.done.Wait()
	err = r.werr
	if cerr := r.enc.Close(); err == nil {
		err = cerr
	}
	if cerr := r.f.Close(); err == nil {
		err = cerr
	}
	r.cleanup()
	return r.frames, r.dropped.Load(), err
}

func (r *Recording) cleanup() {
	if r.ctx != nil {
		r.ctx.Uninit()
		r.ctx.Free()
		r.ctx = nil
	}
}
