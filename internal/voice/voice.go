// Package voice is the spoken front end: record one utterance from the
// microphone, decide whether it was addressed to the assistant, and work out
// which of a few fixed things was asked. Nothing here calls a model.
package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	sampleRate = 16000
	frame      = sampleRate * 30 / 1000 // 30 ms of samples
)

// Clip is one recorded utterance with the numbers needed to tell a bad
// recording from a bad transcription.
type Clip struct {
	WAV       []byte  // 16 kHz mono PCM16
	Seconds   float64 // length of the audio
	Took      float64 // wall-clock seconds from the first loud frame to the end
	Peak      int     // loudest sample, 0 to 32767
	Threshold float64 // level that counted as speech
}

// Record captures one utterance: it waits for speech, then stops after a
// short silence. The microphone is opened by openMic, which differs per
// system.
func Record(ctx context.Context) (*Clip, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out, err := openMic(ctx)
	if err != nil {
		return nil, err
	}
	defer out.Close()

	const (
		startFrames = 3              // ~90 ms of speech to begin
		endSilence  = 30             // ~900 ms of quiet to end
		preRoll     = 10             // ~300 ms kept from before speech began
		maxFrames   = 20 * 1000 / 30 // 20 s cap on one utterance
	)
	buf := make([]byte, frame*2)
	var floor float64 // running estimate of room noise
	var recent, speech [][]byte
	loud, quiet, speaking, seen := 0, 0, false, 0
	var began time.Time
	for {
		if _, err := io.ReadFull(out, buf); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("microphone stopped: %w", err)
		}
		level := rms(buf)
		seen++
		if seen <= 10 { // first 300 ms: learn the room
			floor = math.Max(floor, level)
			continue
		}
		threshold := math.Max(350, floor*3)
		chunk := bytes.Clone(buf)
		if !speaking {
			recent = append(recent, chunk)
			if len(recent) > preRoll {
				recent = recent[1:]
			}
			if level > threshold {
				loud++
			} else {
				loud = 0
				floor = floor*0.95 + level*0.05
			}
			if loud >= startFrames {
				speaking, speech, quiet, began = true, recent, 0, time.Now()
			}
			continue
		}
		speech = append(speech, chunk)
		if level > threshold {
			quiet = 0
		} else {
			quiet++
		}
		if quiet >= endSilence || len(speech) >= maxFrames {
			pcm := bytes.Join(speech, nil)
			return &Clip{WAV: wav(pcm), Seconds: float64(len(pcm)) / 2 / sampleRate, Took: time.Since(began).Seconds() + preRoll*0.03,
				Peak: peak(pcm), Threshold: threshold}, nil
		}
	}
}

func rms(pcm []byte) float64 {
	var sum float64
	for i := 0; i+1 < len(pcm); i += 2 {
		s := float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
		sum += s * s
	}
	return math.Sqrt(sum / float64(len(pcm)/2))
}

func peak(pcm []byte) int {
	top := 0
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(pcm[i:])))
		top = max(top, v, -v)
	}
	return top
}

func wav(pcm []byte) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(&b, binary.LittleEndian, uint16(1)) // mono
	binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	binary.Write(&b, binary.LittleEndian, uint32(sampleRate*2))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

// sized returns the WAV with its two length fields filled in. The model
// streams speech, so it writes 0xFFFFFFFF where the lengths go; aplay and
// afplay accept that, but the Windows player rejects the file as invalid.
func sized(wavData []byte) []byte {
	if len(wavData) < 12 || string(wavData[:4]) != "RIFF" || string(wavData[8:12]) != "WAVE" {
		return wavData
	}
	out := bytes.Clone(wavData)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	for at := 12; at+8 <= len(out); {
		size := int(binary.LittleEndian.Uint32(out[at+4:]))
		if string(out[at:at+4]) == "data" {
			binary.LittleEndian.PutUint32(out[at+4:], uint32(len(out)-at-8))
			break
		}
		if size < 0 || at+8+size > len(out) {
			break
		}
		at += 8 + size + size%2
	}
	return out
}

// Play plays a WAV file and returns when it has finished, so the caller does
// not start listening while the assistant is still talking.
func Play(ctx context.Context, wavData []byte) error {
	wavData = sized(wavData)
	cmd := exec.CommandContext(ctx, "aplay", "-q", "-")
	cmd.Stdin = bytes.NewReader(wavData)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" { // these players only play files
		f, err := os.CreateTemp("", "juno-*.wav")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(wavData)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		cmd = exec.CommandContext(ctx, "afplay", f.Name())
		if runtime.GOOS == "windows" {
			// The path travels in the environment so that no quoting is needed.
			cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
				"(New-Object System.Media.SoundPlayer $env:JUNO_WAV).PlaySync()")
			cmd.Env = append(os.Environ(), "JUNO_WAV="+f.Name())
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not play audio (%s): %s %w", filepath.Base(cmd.Path), strings.TrimSpace(string(out)), err)
	}
	time.Sleep(150 * time.Millisecond) // let the room go quiet
	return nil
}

// Intent is one of the few things the assistant understands.
type Intent int

const (
	None Intent = iota
	Tidy
	Undo
	Trash // move the set-aside duplicates to the system Trash
	Yes
	No
)

var (
	notWord = regexp.MustCompile(`[^a-z0-9' ]+`)
	fillers = map[string]bool{"hey": true, "ok": true, "okay": true, "hi": true, "hello": true, "yo": true}
	undoRe  = regexp.MustCompile(`\b(undo|(put|bring|take|get|move) (it|them|that|those|everything|the \w+|my \w+) (all )?back|restore|revert|change (it|them) back)\b`)
	trashRe = regexp.MustCompile(`\b(delete|trash|remove|erase|get rid of|throw (away|out)|empty|clear( out)?|clean out)\b.*\b(duplicates?|copies)\b`)
	placeRe = regexp.MustCompile(`\b(downloads?|desktop|desk top|documents)\b`)
	tidyRe  = regexp.MustCompile(`\b(clean|tidy|organi[sz]e|sort|declutter|straighten)\b`)
	yesRe   = regexp.MustCompile(`^(yes|yeah|yep|yup|sure|ok|okay|go|go ahead|do it|go for it|please do|sounds good)\b`)
	noRe    = regexp.MustCompile(`^(no|nope|nah|cancel|stop|don't|do not|never mind|nevermind|wait)\b`)
)

func words(text string) []string {
	return strings.Fields(notWord.ReplaceAllString(strings.ToLower(text), " "))
}

// Addressed reports whether a transcript opens with the assistant's name,
// after optional fillers such as "hey" or "okay", and returns what follows.
// "Hey, Juno, clean up" and "Okay Juno undo that" are both addressed, and so
// is a near miss of the name such as "Hey Jumel".
func Addressed(transcript, name string) (rest string, ok bool) {
	w := words(transcript)
	for len(w) > 0 && fillers[w[0]] {
		w = w[1:]
	}
	if len(w) == 0 || !soundsLike(w[0], strings.ToLower(name)) {
		return "", false
	}
	return strings.Join(w[1:], " "), true
}

// soundsLike accepts the name as a transcriber tends to mishear it: the same
// first two letters and only a few letters different, so "Juno" also matches
// "Junot", "Juneau" and "Jumel". Being loose here is safe because a tidy is
// always confirmed and an undo only restores.
func soundsLike(heard, name string) bool {
	if heard == name {
		return true
	}
	if len(name) < 3 || len(heard) < 2 || heard[:2] != name[:2] {
		return false
	}
	return distance(heard, name) <= len(name)/2+1
}

// distance is the number of single-letter edits between two words.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// Place returns the well-known folder a request names ("Downloads",
// "Desktop" or "Documents"), or "" if it names none. The answer is always one
// of those three words: no path is ever built from what was heard.
func Place(rest string) string {
	switch m := placeRe.FindString(rest); {
	case strings.HasPrefix(m, "download"):
		return "Downloads"
	case strings.HasPrefix(m, "desk"):
		return "Desktop"
	case strings.HasPrefix(m, "doc"):
		return "Documents"
	}
	return ""
}

// Request reads the intent of words addressed to the assistant.
func Request(rest string) Intent {
	switch {
	case undoRe.MatchString(rest):
		return Undo
	case trashRe.MatchString(rest):
		return Trash
	case tidyRe.MatchString(rest):
		return Tidy
	}
	return None
}

// Confirmation reads a reply to "Should I go ahead?". The name is not needed:
// the assistant has just asked a question. Anything unclear is None.
func Confirmation(transcript, name string) Intent {
	if rest, ok := Addressed(transcript, name); ok {
		transcript = rest
	}
	w := words(transcript)
	text := strings.Join(w, " ")
	switch {
	case noRe.MatchString(text):
		return No
	case yesRe.MatchString(text) && len(w) <= 4:
		// A yes moves files, so only a short reply counts. "Okay, so now it is
		// asking me..." is someone talking, not agreeing.
		return Yes
	}
	return None
}
