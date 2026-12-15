package whisper

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Never pass transport errors or provider response bodies to logs or the UI.
var (
	errAuth    = errors.New("Speech authentication failed. Check your API key, access and region.")
	errQuota   = errors.New("Speech quota exceeded. Check billing or retry later.")
	errNetwork = errors.New("Speech service unavailable. Check your network and region.")
	errInput   = errors.New("Speech service rejected the request. Check the language and provider settings.")
)

func responseError(status int) error {
	switch status {
	case 401, 403:
		return errAuth
	case 429:
		return errQuota
	case 400, 404, 422:
		return errInput
	default:
		return errNetwork
	}
}

type cloudSession struct {
	ctx context.Context
	providerConfig
	key      string
	http     *http.Client
	endpoint string
	live     *recognition
	sent     int
}

func newCloud(ctx context.Context, p providerConfig) (*cloudSession, error) {
	key, err := protect(p.Keys[p.Provider], true)
	if err != nil {
		return nil, errAuth
	}
	defer clear(key)
	c := &cloudSession{ctx: ctx, providerConfig: p, key: string(key), http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	switch p.Provider {
	case "openai":
		c.endpoint = "https://api.openai.com/v1/audio/transcriptions"
	case "google":
		c.endpoint = "speech.googleapis.com:443"
	case "azure":
		c.endpoint = "wss://" + p.Region + ".stt.speech.microsoft.com/speech/recognition/conversation/cognitiveservices/v1?format=simple&language=" + p.Language
	default:
		return nil, errInput
	}
	return c, nil
}

// One bidirectional stream per VAD segment. A single reader owns the
// transcript. The socket loop sends PCM and samples captions in order.
type recognition struct {
	send    func([]byte) error
	close   func()
	done    chan struct{}
	mu      sync.Mutex
	caption string
	final   string
	err     error
}

func (r *recognition) read(receive func(func(string)) (string, error)) {
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		r.final, r.err = receive(func(v string) { r.mu.Lock(); r.caption = SpeechText(v); r.mu.Unlock() })
	}()
}
func (c *cloudSession) close() {
	if c.live != nil {
		c.live.close()
		c.live = nil
	}
	c.sent = 0
}
func (c *cloudSession) push(audio []byte, finish bool) (string, error) {
	if c.Provider == "openai" {
		if !finish {
			return "", nil
		}
		return c.whisper(audio)
	}
	if c.live == nil {
		ctx, cancel := context.WithTimeout(c.ctx, 55*time.Second)
		var err error
		if c.Provider == "google" {
			c.live, err = c.google(ctx)
		} else {
			c.live, err = c.azure(ctx)
		}
		if err != nil {
			cancel()
			return "", err
		}
		cleanup := c.live.close
		c.live.close = func() { cancel(); cleanup() }
	}
	r := c.live
	if finish {
		defer c.close()
	}
	for c.sent < len(audio) {
		n := min(len(audio), c.sent+8192)
		if err := r.send(audio[c.sent:n]); err != nil {
			select {
			case <-r.done:
				if r.err != nil {
					return "", r.err
				}
			case <-time.After(time.Second):
			case <-c.ctx.Done():
			}
			return "", errNetwork
		}
		c.sent = n
	}
	if !finish {
		select {
		case <-r.done:
			if r.err != nil {
				return "", r.err
			}
			return "", errNetwork
		default:
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.caption, nil
	}
	err := r.send(nil)
	select {
	case <-r.done:
		if r.err != nil {
			return "", r.err
		}
		if err != nil {
			return "", errNetwork
		}
		return SpeechText(r.final), nil
	case <-time.After(20 * time.Second):
		return "", errNetwork
	case <-c.ctx.Done():
		return "", errNetwork
	}
}

func wavHeader(size uint32) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, size+36)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []uint32{16, 0x10001, 16000, 32000, 0x100002})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, size)
	return b.Bytes()
}
func (c *cloudSession) whisper(pcm []byte) (string, error) {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	m.WriteField("model", "whisper-1")
	if c.Language != "" {
		lang, _, _ := strings.Cut(c.Language, "-")
		m.WriteField("language", strings.ToLower(lang))
	}
	file, err := m.CreateFormFile("file", "speech.wav")
	if err != nil {
		return "", errInput
	}
	file.Write(wavHeader(uint32(len(pcm))))
	file.Write(pcm)
	m.Close()
	ctx, cancel := context.WithTimeout(c.ctx, 40*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", c.endpoint, &b)
	if err != nil {
		return "", errInput
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", m.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		return "", errNetwork
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", responseError(res.StatusCode)
	}
	var out struct{ Text *string }
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out) != nil || out.Text == nil {
		return "", errNetwork
	}
	return SpeechText(*out.Text), nil
}
