package whisper

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const realtimeEndpoint = "wss://api.openai.com/v1/realtime?intent=transcription"
const liveModel = "gpt-live-transcribe"

// Only these local messages can reach the UI. Never forward server error text,
// which can contain fragments of credentials, or raw transport errors.
var (
	errAuth    = errors.New("Check the OpenAI API key and GPT Live Transcribe access in Settings > Speech.")
	errQuota   = errors.New("OpenAI speech quota or rate limit reached. Check billing or try again later.")
	errNetwork = errors.New("Could not reach GPT Live Transcribe. Check your connection and try again.")
	errInput   = errors.New("GPT Live Transcribe could not process this audio. Please try again.")
)

type liveEvent struct {
	Type       string
	ItemID     string `json:"item_id"`
	Delta      string
	Transcript *string
	Error      struct{ Code, Type string }
}

func (e liveEvent) failure() error {
	switch e.Error.Code {
	case "invalid_api_key", "model_not_found", "insufficient_permissions", "invalid_organization":
		return errAuth
	case "rate_limit_exceeded", "insufficient_quota":
		return errQuota
	}
	switch e.Error.Type {
	case "authentication_error":
		return errAuth
	case "insufficient_quota", "rate_limit_error":
		return errQuota
	case "server_error":
		return errNetwork
	}
	return errInput
}

// Each local VAD segment has a fresh transcription session and one manual
// commit. There is no remote connection or audio transfer during idle time.
type realtimeSession struct {
	ctx           context.Context
	endpoint      string
	protected     []byte
	ws            *websocket.Conn
	cancel        context.CancelFunc
	events        chan liveEvent
	sent, samples int
	item          string
	partial       strings.Builder
}

func newRealtime(ctx context.Context, p providerConfig, endpoint string) (*realtimeSession, error) {
	if endpoint == "" {
		endpoint = realtimeEndpoint
	}
	if !p.valid() || p.Provider != realtimeProvider {
		return nil, errAuth
	}
	return &realtimeSession{ctx: ctx, endpoint: endpoint, protected: p.Key}, nil
}
func (c *realtimeSession) close() {
	if c.ws != nil {
		c.cancel()
		c.ws.CloseNow()
		c.ws = nil
	}
	c.sent, c.samples = 0, 0
	c.item = ""
	c.partial.Reset()
}

func (c *realtimeSession) start() error {
	key, err := protect(c.protected, true)
	if err != nil {
		return errAuth
	}
	defer clear(key)
	setup, done := context.WithTimeout(c.ctx, 12*time.Second)
	defer done()
	ws, res, err := websocket.Dial(setup, c.endpoint, &websocket.DialOptions{
		HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		HTTPHeader: http.Header{"Authorization": {"Bearer " + string(key)}},
	})
	if err != nil {
		if res != nil {
			switch res.StatusCode {
			case 401, 403:
				return errAuth
			case 429:
				return errQuota
			case 400:
				return errInput
			}
		}
		return errNetwork
	}
	ws.SetReadLimit(1 << 20)
	// https://developers.openai.com/api/docs/guides/realtime-transcription/
	input := frame{"format": frame{"type": "audio/pcm", "rate": 24000}, "transcription": frame{"model": liveModel}, "turn_detection": nil}
	update := frame{"type": "session.update", "session": frame{"type": "transcription", "audio": frame{"input": input}}}
	if wsjson.Write(setup, ws, update) != nil {
		ws.CloseNow()
		return errNetwork
	}
	for {
		var e liveEvent
		if wsjson.Read(setup, ws, &e) != nil {
			ws.CloseNow()
			return errNetwork
		}
		if e.Type == "error" {
			ws.CloseNow()
			return e.failure()
		}
		if e.Type == "session.updated" {
			break
		}
	}
	ctx, cancel := context.WithCancel(c.ctx)
	c.ws, c.cancel = ws, cancel
	events := make(chan liveEvent, 128)
	c.events = events
	go func() {
		defer close(events)
		for {
			var e liveEvent
			if wsjson.Read(ctx, ws, &e) != nil {
				return
			}
			select {
			case events <- e:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

// The capture worklet and local detector use mono PCM16 at 16 kHz. Interpolate
// at 3:2 with a segment-wide phase so packet boundaries never repeat samples.
func (c *realtimeSession) resample(pcm []byte, finish bool) []byte {
	n := len(pcm) / 2
	out := make([]byte, 0, (len(pcm)-c.sent)*3/2+4)
	sample := func(i int) int { return int(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) }
	for c.samples*2 < 3*n {
		i, frac := c.samples*2/3, c.samples*2%3
		if i+1 >= n && !finish {
			break
		}
		v := ((3-frac)*sample(i) + frac*sample(min(i+1, n-1))) / 3
		out = binary.LittleEndian.AppendUint16(out, uint16(v))
		c.samples++
	}
	c.sent = len(pcm)
	return out
}
func (c *realtimeSession) write(v frame) error {
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	if wsjson.Write(ctx, c.ws, v) != nil {
		return errNetwork
	}
	return nil
}

func (c *realtimeSession) push(pcm []byte, finish bool) (string, error) {
	if finish {
		defer c.close()
	}
	if c.ws == nil {
		if len(pcm) < bytesPerSecond/10 {
			return "", nil
		}
		if err := c.start(); err != nil {
			return "", err
		}
	}
	// Send the initial pre-roll in bounded chunks of at most 100 ms.
	for audio := c.resample(pcm, finish); len(audio) > 0; {
		n := min(len(audio), 4800)
		encoded := base64.StdEncoding.EncodeToString(audio[:n])
		audio = audio[n:]
		if err := c.write(frame{"type": "input_audio_buffer.append", "audio": encoded}); err != nil {
			return "", err
		}
	}
	if !finish {
		for {
			select {
			case e, ok := <-c.events:
				if !ok {
					return "", errNetwork
				}
				if err := c.accept(e); err != nil {
					return "", err
				}
			default:
				return SpeechText(c.partial.String()), nil
			}
		}
	}

	if err := c.write(frame{"type": "input_audio_buffer.commit"}); err != nil {
		return "", err
	}
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	// The commit acknowledgement and completion can arrive in either order.
	// Only the acknowledged item's authoritative transcript can enter chat.
	var committed string
	completed := make(map[string]string)
	for {
		select {
		case <-c.ctx.Done():
			return "", errNetwork
		case <-timer.C:
			return "", errNetwork
		case e, ok := <-c.events:
			if !ok {
				return "", errNetwork
			}
			if err := c.accept(e); err != nil {
				return "", err
			}
			switch e.Type {
			case "input_audio_buffer.committed":
				if e.ItemID == "" || committed != "" {
					return "", errInput
				}
				committed = e.ItemID
			case "conversation.item.input_audio_transcription.completed":
				if e.ItemID == "" || e.Transcript == nil || len(completed) >= 8 {
					return "", errInput
				}
				completed[e.ItemID] = *e.Transcript
			}
			if text, ok := completed[committed]; ok {
				return SpeechText(text), nil
			}
		}
	}
}
func (c *realtimeSession) accept(e liveEvent) error {
	switch e.Type {
	case "error", "conversation.item.input_audio_transcription.failed":
		return e.failure()
	case "conversation.item.input_audio_transcription.delta":
		if c.item == "" {
			c.item = e.ItemID
		}
		if e.ItemID != "" && e.ItemID == c.item {
			if c.partial.Len()+len(e.Delta) > 1<<20 {
				return errInput
			}
			c.partial.WriteString(e.Delta)
		}
	}
	return nil
}
