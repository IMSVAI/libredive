package whisper

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const fixtureKey = "synthetic-key-59"

func TestLiveFailureAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		code string
		want error
	}{{"invalid_api_key", errAuth}, {"insufficient_quota", errQuota}, {"bad_audio", errInput}} {
		var ev liveEvent
		raw := fmt.Sprintf(`{"type":"conversation.item.input_audio_transcription.failed","error":{"code":%q,"message":"synthetic-key-59"}}`, tc.code)
		if json.Unmarshal([]byte(raw), &ev) != nil || new(realtimeSession).accept(ev) != tc.want {
			t.Fatal(tc.code)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(closed)
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		var v frame
		if wsjson.Read(ctx, ws, &v) != nil || wsjson.Write(ctx, ws, frame{"type": "session.updated"}) != nil {
			t.Error("handshake")
			return
		}
		for {
			var msg frame
			if wsjson.Read(ctx, ws, &msg) != nil {
				return
			}
			if msg["type"] == "input_audio_buffer.commit" {
				t.Error("cancel committed audio")
			}
		}
	}))
	defer srv.Close()
	key, err := protect([]byte(fixtureKey), false)
	if err != nil {
		t.Fatal(err)
	}
	session, err := newRealtime(ctx, providerConfig{Provider: realtimeProvider, Key: key}, "ws"+strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.push(make([]byte, 6400), false); err != nil {
		t.Fatal(err)
	}
	session.close()
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("cancel did not close connection")
	}
}

func TestProviderMigration(t *testing.T) {
	for _, name := range []string{"openai", "azure", "google", "local"} {
		root := t.TempDir()
		path := filepath.Join(root, "whisper", "provider.json")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		data := fmt.Sprintf(`{"provider":%q,"keys":{"google":"YWJj"},"languageCode":"ko-KR","region":"westus"}`, name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		s := newStore(root, specs{})
		raw, err := os.ReadFile(path)
		if err != nil || strings.TrimSpace(string(raw)) != `{"provider":"local"}` || s.provider.Provider != "local" || len(s.provider.Key) != 0 {
			t.Fatal(name, err)
		}
	}
}
func TestLiveProviderSettings(t *testing.T) {
	root := t.TempDir()
	s := newStore(root, specs{})
	call := func(body string, status int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		w := httptest.NewRecorder()
		s.providerSettings(w, httptest.NewRequest(method, "/", strings.NewReader(body)))
		if w.Code != status || strings.Contains(w.Body.String(), fixtureKey) || strings.Contains(w.Body.String(), "protectedKey") {
			t.Fatal("unexpected settings response", w.Code)
		}
		return w.Body.String()
	}
	call(`{"provider":"google"}`, 400)
	call(`{"provider":"openai-realtime"}`, 400)
	call(`{"provider":"openai-realtime","apiKey":"synthetic-key-59"}`, 200)
	data, err := os.ReadFile(filepath.Join(s.dir, "provider.json"))
	if err != nil || bytes.Contains(data, []byte(fixtureKey)) {
		t.Fatal("plaintext key or missing settings")
	}
	s = newStore(root, specs{})
	if !strings.Contains(call("", 200), `"configured":true`) {
		t.Fatal("missing saved key")
	}
	plain, err := protect(s.provider.Key, true)
	if err != nil || string(plain) != fixtureKey {
		t.Fatal("DPAPI restore failed")
	}
	call(`{"provider":"local"}`, 200)
	call(`{"provider":"openai-realtime"}`, 200)
	s.recording = true
	call(`{"provider":"local"}`, 409)
	s.recording = false
	if !strings.Contains(call(`{"provider":"openai-realtime","clearKey":true}`, 200), `"provider":"local"`) {
		t.Fatal("clear")
	}
	s = newStore(root, specs{})
	call(`{"provider":"openai-realtime"}`, 400)
}
func TestResampleBoundaries(t *testing.T) {
	pcm := make([]byte, 32000)
	for i := 0; i < 16000; i++ {
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(i*3-24000))
	}
	var c realtimeSession
	var got []byte
	for n := 2; n < len(pcm); n += 514 {
		got = append(got, c.resample(pcm[:n], false)...)
	}
	got = append(got, c.resample(pcm, true)...)
	if len(got) != 48000 {
		t.Fatal(len(got))
	}
	for i := 0; i < 23999; i++ {
		if int(int16(binary.LittleEndian.Uint16(got[2*i:]))) != i*2-24000 {
			t.Fatal("phase discontinuity", i)
		}
	}
}

func TestLiveDictation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var sessions atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+fixtureKey || r.URL.Query().Get("intent") != "transcription" {
			t.Error("wrong auth or intent")
			return
		}
		turn := sessions.Add(1)
		if turn == 3 {
			http.Error(w, fixtureKey, 401)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		write := func(v frame) {
			if err := wsjson.Write(ctx, conn, v); err != nil {
				t.Error(err)
			}
		}
		write(frame{"type": "session.created"})
		var cfg struct {
			Type    string
			Session struct {
				Type  string
				Audio struct {
					Input struct {
						Format struct {
							Type string
							Rate int
						}
						Transcription struct{ Model string }
						VAD           json.RawMessage `json:"turn_detection"`
					}
				}
			}
		}
		if err := wsjson.Read(ctx, conn, &cfg); err != nil {
			t.Error(err)
			return
		}
		in := cfg.Session.Audio.Input
		if cfg.Type != "session.update" || cfg.Session.Type != "transcription" || in.Format.Type != "audio/pcm" || in.Format.Rate != 24000 || in.Transcription.Model != "gpt-live-transcribe" || string(in.VAD) != "null" {
			t.Error("wrong session config")
			return
		}
		write(frame{"type": "session.updated"})
		size := 0
		for {
			var req struct{ Type, Audio string }
			if err := wsjson.Read(ctx, conn, &req); err != nil {
				t.Error(err)
				return
			}
			switch req.Type {
			case "input_audio_buffer.append":
				pcm, err := base64.StdEncoding.DecodeString(req.Audio)
				if err != nil || len(pcm) == 0 {
					t.Error("invalid audio")
					return
				}
				if size == 0 {
					for _, delta := range []string{"[MUSIC] 안", "녕"} {
						write(frame{"type": "conversation.item.input_audio_transcription.delta", "item_id": "current", "delta": delta})
					}
				}
				size += len(pcm)
			case "input_audio_buffer.commit":
				if size < 16000 {
					t.Error("missing PCM")
				}
				ack := frame{"type": "input_audio_buffer.committed", "item_id": "current"}
				if turn == 1 {
					write(ack)
				}
				write(frame{"type": "conversation.item.input_audio_transcription.completed", "item_id": "unrelated", "transcript": "wrong"})
				transcript := "안녕하세요 (keyboard clicking)"
				if turn == 2 {
					transcript = "[BLANK_AUDIO]"
				}
				write(frame{"type": "conversation.item.input_audio_transcription.completed", "item_id": "current", "transcript": transcript})
				if turn == 2 {
					write(ack)
				}
				return
			default:
				t.Error(req.Type)
				return
			}
		}
	}))
	defer mock.Close()
	s := newStore(t.TempDir(), specs{})
	s.realtimeURL = "ws" + strings.TrimPrefix(mock.URL, "http") + "/v1/realtime?intent=transcription"
	mux := http.NewServeMux()
	s.Register(ctx, mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/settings/whisper/provider", strings.NewReader(`{"provider":"openai-realtime","apiKey":"synthetic-key-59"}`)))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	app := httptest.NewServer(mux)
	defer app.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(app.URL, "http")+"/api/dictation/ws", &websocket.DialOptions{Subprotocols: []string{"dictation"}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	read := func() frame {
		t.Helper()
		var f frame
		if err := wsjson.Read(ctx, ws, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	send := func(b []byte) {
		if err := ws.Write(ctx, websocket.MessageBinary, b); err != nil {
			t.Fatal(err)
		}
	}
	if read()["type"] != "ready" {
		t.Fatal("not ready")
	}
	send(make([]byte, 32000))
	for i := range 3 {
		send(bytes.Repeat([]byte{0, 31}, 16000))
		if read()["type"] != "speech.start" {
			t.Fatal("missing speech start")
		}
		if i == 2 {
			if f := read(); f["type"] != "error" || f["message"] != errAuth.Error() {
				t.Fatal("unsafe error")
			}
			break
		}
		for {
			f := read()
			if f["type"] != "partial" {
				t.Fatal(f)
			}
			if f["text"] == "안녕" {
				break
			}
		}
		if i == 0 {
			send(make([]byte, 32000))
		} else if err := wsjson.Write(ctx, ws, frame{"type": "flush"}); err != nil {
			t.Fatal(err)
		}
		f := read()
		if f["type"] != "final" || f["text"] != []string{"안녕하세요", ""}[i] || f["reason"] != []string{"pause", "flush"}[i] {
			t.Fatal(f)
		}
	}
	if sessions.Load() != 3 {
		t.Fatal(sessions.Load())
	}
}
