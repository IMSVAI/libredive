package whisper

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// Azure Speech SDK wire format. Text frames have MIME-style headers.
// Binary audio has a two-byte big-endian header length and an empty end frame.
func (c *cloudSession) azure(ctx context.Context) (*recognition, error) {
	var id [16]byte
	rand.Read(id[:])
	request := hex.EncodeToString(id[:])
	headers := http.Header{}
	headers.Set("Ocp-Apim-Subscription-Key", c.key)
	headers.Set("X-ConnectionId", request)
	ws, res, err := websocket.Dial(ctx, c.endpoint, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: headers})
	if err != nil {
		if res != nil {
			return nil, responseError(res.StatusCode)
		}
		return nil, errNetwork
	}
	ws.SetReadLimit(1 << 20)
	header := func(path, mime string) string {
		return "Path: " + path + "\r\nX-RequestId: " + request + "\r\nX-Timestamp: " + time.Now().UTC().Format(time.RFC3339Nano) + "\r\nContent-Type: " + mime + "\r\n\r\n"
	}
	config := header("speech.config", "application/json") + `{"context":{"system":{"name":"Libredive","version":"1"},"os":{"platform":"Windows"}}}`
	if ws.Write(ctx, websocket.MessageText, []byte(config)) != nil {
		ws.CloseNow()
		return nil, errNetwork
	}
	r := &recognition{close: func() { ws.CloseNow() }, send: func(data []byte) error {
		h := header("audio", "audio/x-wav")
		b := binary.BigEndian.AppendUint16(nil, uint16(len(h)))
		b = append(b, h...)
		return ws.Write(ctx, websocket.MessageBinary, append(b, data...))
	}}
	if r.send(wavHeader(0x7fffffff)) != nil {
		r.close()
		return nil, errNetwork
	}
	r.read(func(partial func(string)) (string, error) {
		var final string
		for {
			_, b, err := ws.Read(ctx)
			if err != nil {
				return "", errNetwork
			}
			h, body, _ := strings.Cut(string(b), "\r\n\r\n")
			var path string
			for _, line := range strings.Split(h, "\r\n") {
				k, v, _ := strings.Cut(line, ":")
				if strings.EqualFold(k, "Path") {
					path = strings.ToLower(strings.TrimSpace(v))
				}
			}
			switch path {
			case "turn.end":
				return final, nil
			case "speech.hypothesis", "speech.phrase":
				var result struct{ Text, DisplayText, RecognitionStatus string }
				if json.Unmarshal([]byte(body), &result) != nil {
					return "", errNetwork
				}
				if path == "speech.hypothesis" {
					partial(final + " " + result.Text)
					continue
				}
				switch result.RecognitionStatus {
				case "Success":
					final = strings.TrimSpace(final + " " + result.DisplayText)
					partial(final)
				case "NoMatch", "InitialSilenceTimeout", "BabbleTimeout", "EndOfDictation":
				default:
					return "", errInput
				}
			}
		}
	})
	return r, nil
}
