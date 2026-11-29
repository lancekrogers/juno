//go:build darwin || windows

package voice

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/gen2brain/malgo"
)

// mic reads the default input device through miniaudio, which converts
// whatever the device delivers (for example 96 kHz) to 16 kHz mono PCM16.
// Recording through ffmpeg's avfoundation input lost about half the samples
// on a 96 kHz display microphone.
type mic struct {
	ctx    *malgo.AllocatedContext
	device *malgo.Device
	data   chan []byte
	rest   []byte
	done   <-chan struct{}
	once   sync.Once
}

func openMic(ctx context.Context) (io.ReadCloser, error) {
	mctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("could not start audio: %w", err)
	}
	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatS16
	config.Capture.Channels = 1
	config.SampleRate = sampleRate
	m := &mic{ctx: mctx, data: make(chan []byte, 512), done: ctx.Done()}
	// The callback runs on the audio thread and must never block: if the
	// reader falls far behind, audio is dropped rather than stalling capture.
	m.device, err = malgo.InitDevice(mctx.Context, config, malgo.DeviceCallbacks{Data: func(_, in []byte, _ uint32) {
		select {
		case m.data <- append([]byte(nil), in...):
		default:
		}
	}})
	if err == nil {
		if err = m.device.Start(); err != nil {
			m.device.Uninit()
		}
	}
	if err != nil {
		_ = mctx.Uninit()
		mctx.Free()
		return nil, fmt.Errorf("could not start the microphone: %w", err)
	}
	return m, nil
}

func (m *mic) Read(p []byte) (int, error) {
	if len(m.rest) == 0 {
		select {
		case m.rest = <-m.data:
		case <-m.done:
			return 0, io.ErrClosedPipe
		}
	}
	n := copy(p, m.rest)
	m.rest = m.rest[n:]
	return n, nil
}

func (m *mic) Close() error {
	m.once.Do(func() {
		m.device.Uninit()
		_ = m.ctx.Uninit()
		m.ctx.Free()
	})
	return nil
}
