package audio

import (
	"encoding/binary"
	"sync"

	"github.com/ebitengine/oto/v3"
)

var globalDevice = &audioDevice{
	engines: make(map[*Engine]struct{}),
}

type audioDevice struct {
	mu      sync.Mutex
	engines map[*Engine]struct{}

	initOnce sync.Once
	initErr  error
	ctx      *oto.Context
	player   *oto.Player
	accum    []float64
}

func (d *audioDevice) ensureStarted() error {
	d.initOnce.Do(func() {
		ctx, readyChan, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   SampleRate,
			ChannelCount: Channels,
			Format:       oto.FormatSignedInt16LE,
		})
		if err != nil {
			d.initErr = err
			return
		}
		<-readyChan
		d.ctx = ctx
		d.player = ctx.NewPlayer(&rootReader{dev: d})
		d.player.Play()
	})
	return d.initErr
}

func (d *audioDevice) registerEngine(e *Engine) {
	d.mu.Lock()
	d.engines[e] = struct{}{}
	d.mu.Unlock()
}

func (d *audioDevice) unregisterEngine(e *Engine) {
	d.mu.Lock()
	delete(d.engines, e)
	d.mu.Unlock()
}

type rootReader struct {
	dev *audioDevice
}

func (r *rootReader) Read(p []byte) (int, error) {
	aligned := (len(p) / BytesPerFrame) * BytesPerFrame
	samples := aligned / 2
	if samples == 0 {
		for i := range p {
			p[i] = 0
		}
		return len(p), nil
	}

	r.dev.mu.Lock()
	if cap(r.dev.accum) < samples {
		r.dev.accum = make([]float64, samples)
	}
	accum := r.dev.accum[:samples]
	for i := range accum {
		accum[i] = 0
	}
	engines := make([]*Engine, 0, len(r.dev.engines))
	for e := range r.dev.engines {
		engines = append(engines, e)
	}
	r.dev.mu.Unlock()

	for _, e := range engines {
		e.mixInto(accum)
	}

	for i := 0; i < samples; i++ {
		v := clampInt16(accum[i])
		binary.LittleEndian.PutUint16(p[i*2:i*2+2], uint16(v))
	}
	for i := aligned; i < len(p); i++ {
		p[i] = 0
	}
	return len(p), nil
}
