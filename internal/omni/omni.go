// Package omni talks to a local multimodal model served by Ollama: structured
// chat over an image or audio clip, transcription, and speech.
package omni

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

// Client is safe for sequential use. Base is the Ollama root, for example
// http://127.0.0.1:11434.
type Client struct {
	Base  string
	Model string
	Voice string
	HTTP  *http.Client
}

func New(base, model, voice string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Model: model, Voice: voice, HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// ErrAnswer marks a reply that arrived but could not be used, as opposed to
// the model being unreachable. Builds of the model differ in how much they
// write, so a caller should be able to carry on past one bad answer.
var ErrAnswer = errors.New("model answer is not the expected JSON")

type message struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

// Chat sends one system and one user message, optionally with one media file
// (an image, or a 16 kHz mono PCM16 WAV clip), and decodes the model's JSON
// answer, constrained by schema, into out.
func (c *Client) Chat(ctx context.Context, system, user string, media []byte, schema any, temperature float64, out any) error {
	msg := message{Role: "user", Content: user}
	if len(media) > 0 {
		msg.Images = []string{base64.StdEncoding.EncodeToString(media)}
	}
	body := map[string]any{
		"model": c.Model, "stream": false, "think": false, "format": schema,
		"messages": []message{{Role: "system", Content: system}, msg},
		// No num_ctx: the transcription and speech routes take no options and
		// load the model at the server default. Asking for a different size here
		// makes Ollama reload the model on every switch between looking and
		// talking (measured: 5 to 7 s each time).
		"options": map[string]any{"temperature": temperature, "num_predict": 400, "seed": 42},
	}
	var reply struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := c.postJSON(ctx, "/api/chat", body, &reply); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(reply.Message.Content), out); err != nil {
		return fmt.Errorf("%w: %v", ErrAnswer, err)
	}
	return nil
}

// Transcribe returns the words spoken in a WAV clip.
func (c *Client) Transcribe(ctx context.Context, wav []byte) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("model", c.Model); err != nil {
		return "", err
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="utterance.wav"`)
	h.Set("Content-Type", "audio/wav")
	part, err := w.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(wav); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/v1/audio/transcriptions", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	data, err := c.do(req)
	if err != nil {
		return "", err
	}
	var result struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("transcription answer: %w", err)
	}
	return strings.TrimSpace(result.Text), nil
}

// Speak returns text spoken as a WAV file.
func (c *Client) Speak(ctx context.Context, text string) ([]byte, error) {
	payload, err := json.Marshal(map[string]string{"model": c.Model, "input": text, "voice": c.Voice, "response_format": "wav"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/v1/audio/speech", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req)
}

// Ready reports, in plain words, why the model cannot be used right now: the
// server is not running or the model has not been downloaded.
func (c *Client) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/api/tags", nil)
	if err != nil {
		return err
	}
	data, err := c.do(req)
	if err != nil {
		return fmt.Errorf("Ollama did not respond at %s. Is it running?", c.Base)
	}
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &tags); err != nil {
		return fmt.Errorf("Ollama gave an answer that could not be read: %w", err)
	}
	for _, m := range tags.Models {
		if m.Name == c.Model || m.Name == c.Model+":latest" || strings.TrimSuffix(m.Name, ":latest") == c.Model {
			return nil
		}
	}
	return fmt.Errorf("the model %s is not installed. Run: ollama pull %s", c.Model, c.Model)
}

func (c *Client) postJSON(ctx context.Context, route string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+route, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	data, err := c.do(req)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("local model at %s did not respond: %w", c.Base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("local model %s: HTTP %d: %s", req.URL.Path, resp.StatusCode, strings.TrimSpace(string(data[:min(len(data), 300)])))
	}
	return data, nil
}
