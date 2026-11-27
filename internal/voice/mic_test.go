package voice

import (
	"context"
	"io"
	"os"
	"testing"
	"time"
)

// TestMicRate checks that the microphone delivers audio at real-time speed.
// It needs a real input device, so it only runs when JUNO_MIC_TEST is set.
func TestMicRate(t *testing.T) {
	if os.Getenv("JUNO_MIC_TEST") == "" {
		t.Skip("set JUNO_MIC_TEST=1 to open the microphone")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	in, err := openMic(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	buf := make([]byte, frame*2)
	if _, err := io.ReadFull(in, buf); err != nil { // skip device start-up
		t.Fatal(err)
	}
	start, got := time.Now(), 0
	for time.Since(start) < 4*time.Second {
		n, err := io.ReadFull(in, buf)
		if err != nil {
			t.Fatal(err)
		}
		got += n
	}
	speed := float64(got) / 2 / sampleRate / time.Since(start).Seconds()
	t.Logf("%d bytes in %.1f s = %.2f x real time, peak %d", got, time.Since(start).Seconds(), speed, peak(buf))
	if speed < 0.95 || speed > 1.05 {
		t.Errorf("microphone delivers %.2f x real time, want 1.00", speed)
	}
}
