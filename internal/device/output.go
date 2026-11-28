// Package device adapts the engine to system audio via miniaudio (malgo).
// It is the only package that uses cgo.
package device

import (
	"fmt"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/1xxalexx1/shed/internal/engine"
)

// Config selects the output device settings.
type Config struct {
	SampleRate   int // default 48000
	BufferFrames int // period size hint, default 256
	// Null uses miniaudio's null backend: a fake device that still runs the
	// callback in real time. For tests and machines without audio.
	Null bool
}

// Output is an open playback device feeding an engine.
type Output struct {
	ctx  *malgo.AllocatedContext
	dev  *malgo.Device
	eng  *engine.Engine
	l, r []float32
	rate int
}

// maxCallback is the largest callback we pre-size scratch buffers for.
// Larger callbacks are processed in chunks of this size.
const maxCallback = 8192

// OpenOutput opens and starts the default playback device.
func OpenOutput(eng *engine.Engine, cfg Config) (*Output, error) {
	if cfg.SampleRate == 0 {
		cfg.SampleRate = 48000
	}
	if cfg.BufferFrames == 0 {
		cfg.BufferFrames = 256
	}
	var backends []malgo.Backend
	if cfg.Null {
		backends = []malgo.Backend{malgo.BackendNull}
	}
	ctx, err := malgo.InitContext(backends, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("couldn't start the audio system: %w", err)
	}
	o := &Output{ctx: ctx, eng: eng, rate: cfg.SampleRate,
		l: make([]float32, maxCallback), r: make([]float32, maxCallback)}

	dc := malgo.DefaultDeviceConfig(malgo.Playback)
	dc.Playback.Format = malgo.FormatF32
	dc.Playback.Channels = 2
	dc.SampleRate = uint32(cfg.SampleRate)
	dc.PeriodSizeInFrames = uint32(cfg.BufferFrames)
	dc.Alsa.NoMMap = 1

	dev, err := malgo.InitDevice(ctx.Context, dc, malgo.DeviceCallbacks{Data: o.callback})
	if err != nil {
		ctx.Uninit()
		ctx.Free()
		return nil, fmt.Errorf("couldn't open audio device 'default': %w. Check that sound works in other apps", err)
	}
	o.dev = dev
	if err := dev.Start(); err != nil {
		o.Close()
		return nil, fmt.Errorf("couldn't start audio device: %w", err)
	}
	return o, nil
}

// callback runs on the audio thread. No allocation, no locks.
func (o *Output) callback(out, _ []byte, frames uint32) {
	n := int(frames)
	if n == 0 || len(out) < n*8 {
		return
	}
	buf := unsafe.Slice((*float32)(unsafe.Pointer(&out[0])), n*2)
	for done := 0; done < n; {
		c := min(n-done, maxCallback)
		l, r := o.l[:c], o.r[:c]
		o.eng.Process(l, r)
		dst := buf[done*2 : (done+c)*2]
		for i := 0; i < c; i++ {
			dst[2*i] = l[i]
			dst[2*i+1] = r[i]
		}
		done += c
	}
}

// SampleRate reports the device rate.
func (o *Output) SampleRate() int { return o.rate }

// Close stops and releases the device.
func (o *Output) Close() {
	if o.dev != nil {
		o.dev.Uninit()
		o.dev = nil
	}
	if o.ctx != nil {
		o.ctx.Uninit()
		o.ctx.Free()
		o.ctx = nil
	}
}
