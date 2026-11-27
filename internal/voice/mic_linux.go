package voice

import (
	"context"
	"fmt"
	"io"
	"os/exec"
)

type process struct {
	io.Reader
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

func (p process) Close() error {
	p.cancel()
	return p.cmd.Wait()
}

// openMic streams the default microphone as raw 16 kHz mono PCM16 with
// arecord (ALSA / PipeWire).
func openMic(ctx context.Context) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "arecord", "-q", "-f", "S16_LE", "-r", "16000", "-c", "1", "-t", "raw")
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		return nil, fmt.Errorf("could not start the microphone (arecord): %w", err)
	}
	return process{out, cmd, cancel}, nil
}
