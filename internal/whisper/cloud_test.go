package whisper

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "cloud.google.com/go/speech/apiv1/speechpb"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type mockSpeechTransport struct{ calls int }

func (m *mockSpeechTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	if r.URL.String() != "https://api.openai.com/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer "+testKey {
		return nil, errInput
	}
	m.calls++
	code, body := 200, `{"text":"[BLANK_AUDIO]"}`
	if m.calls == 2 {
		body = `{"text":"[MUSIC] 안녕"}`
	}
	if m.calls == 3 {
		code = 403
		body = testKey
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestCloudDictationSocket(t *testing.T) {
	// Replace only outbound HTTP during this serial test. The local socket uses
	// its own transport so no fixture credentials or audio can leave the process.
	old := http.DefaultTransport
	mock := new(mockSpeechTransport)
	http.DefaultTransport = mock
	defer func() { http.DefaultTransport = old }()
	mux := http.NewServeMux()
	s := newStore(t.TempDir(), specs{})
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	s.Register(ctx, mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/settings/whisper/provider", strings.NewReader(`{"provider":"openai","apiKey":"synthetic-key-58"}`)))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/dictation", nil))
	if !strings.Contains(w.Body.String(), `"available":true`) {
		t.Fatal(w.Body.String())
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/dictation/ws", &websocket.DialOptions{HTTPClient: &http.Client{Transport: old}, Subprotocols: []string{"dictation"}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	read := func(kind string) frame {
		var f frame
		if err := wsjson.Read(ctx, ws, &f); err != nil || f["type"] != kind {
			t.Fatal(kind, err, f)
		}
		return f
	}
	read("ready")
	for i := range 3 {
		if err = ws.Write(ctx, websocket.MessageBinary, append(bytes.Repeat([]byte{0, 31}, 16000), make([]byte, 32000)...)); err != nil {
			t.Fatal(err)
		}
		read("speech.start")
		if i == 2 {
			if read("error")["message"] != errAuth.Error() {
				t.Fatal("auth error not sanitized")
			}
		} else if f := read("final"); f["text"] != []string{"", "안녕"}[i] || f["reason"] != "pause" {
			t.Fatal(f)
		}
	}
}

const testKey = "synthetic-key-58"

func TestProviderSettings(t *testing.T) {
	root := t.TempDir()
	s := newStore(root, specs{})
	call := func(body string, status int) string {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		w := httptest.NewRecorder()
		s.providerSettings(w, httptest.NewRequest(method, "/", strings.NewReader(body)))
		if w.Code != status || strings.Contains(w.Body.String(), testKey) {
			t.Fatal("unexpected settings response", w.Code)
		}
		return w.Body.String()
	}
	call(`{"provider":"azure","region":"fake.example","apiKey":"synthetic-key-58","languageCode":"ko-KR"}`, 400)
	call(`{"provider":"google","languageCode":"ko-KR"}`, 400)
	call(`{"provider":"google","apiKey":"synthetic-key-58","languageCode":"ko-KR"}`, 200)
	data, err := os.ReadFile(filepath.Join(s.dir, "provider.json"))
	if err != nil || bytes.Contains(data, []byte(testKey)) {
		t.Fatal("plaintext key or missing settings")
	}
	s = newStore(root, specs{})
	if !strings.Contains(call("", 200), `"google":true`) {
		t.Fatal("missing saved key")
	}
	c, err := newCloud(t.Context(), s.provider)
	if err != nil || c.key != testKey {
		t.Fatal("could not restore key")
	}
	call(`{"provider":"local"}`, 200)
	call(`{"provider":"google"}`, 200)
	s.recording = true
	call(`{"provider":"local"}`, 409)
	s.recording = false
	if !strings.Contains(call(`{"provider":"google","clearKey":true}`, 200), `"provider":"local"`) {
		t.Fatal("clear")
	}
	call(`{"provider":"google"}`, 400)
}
func testCloud(t *testing.T, p string) *cloudSession {
	key, err := protect([]byte(testKey), false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := newCloud(t.Context(), providerConfig{Provider: p, Language: "ko-KR", Region: "koreacentral", Keys: map[string][]byte{p: key}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.close)
	return c
}
func TestWhisperHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/denied" {
			http.Error(w, testKey, 401)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey || r.FormValue("model") != "whisper-1" || r.FormValue("language") != "ko" {
			t.Error("invalid form")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		wav, _ := io.ReadAll(f)
		if len(wav) <= 44 || string(wav[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(wav[40:])) != len(wav)-44 {
			t.Error("invalid wave")
		}
		fmt.Fprint(w, `{"text":"[MUSIC] hello (click)"}`)
	}))
	defer srv.Close()
	c := testCloud(t, "openai")
	c.endpoint = srv.URL
	var events []frame
	st := stream{cloud: c, emit: func(f frame) error { events = append(events, f); return nil }}
	if err := st.feed(bytes.Repeat([]byte{0, 31}, 16000)); err != nil {
		t.Fatal(err)
	}
	if err := st.feed(make([]byte, 32000)); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0]["type"] != "speech.start" || events[1]["type"] != "final" || events[1]["text"] != "hello" {
		t.Fatal(events)
	}
	c.endpoint += "/denied"
	if _, err := c.whisper(nil); err != errAuth {
		t.Fatal("unsafe auth response")
	}
	srv.Close()
	if _, err := c.whisper(nil); err != errNetwork {
		t.Fatal("connection failure")
	}
}

type googleMock struct{ pb.UnimplementedSpeechServer }

func (googleMock) StreamingRecognize(s pb.Speech_StreamingRecognizeServer) error {
	key := metadata.ValueFromIncomingContext(s.Context(), "x-goog-api-key")
	msg, err := s.Recv()
	if err != nil {
		return err
	}
	cfg := msg.GetStreamingConfig()
	if len(key) != 1 || key[0] != testKey || !cfg.GetInterimResults() || cfg.GetConfig().GetLanguageCode() != "ko-KR" {
		return errInput
	}
	for {
		_, err = s.Recv()
		final := err == io.EOF
		if err != nil && !final {
			return err
		}
		text := "hello"
		if final {
			text = "hello there [MUSIC]"
		}
		err = s.Send(&pb.StreamingRecognizeResponse{Results: []*pb.StreamingRecognitionResult{{IsFinal: final, Alternatives: []*pb.SpeechRecognitionAlternative{{Transcript: text}}}}})
		if final || err != nil {
			return err
		}
	}
}
func TestGoogleStream(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterSpeechServer(srv, googleMock{})
	go srv.Serve(ln)
	defer srv.Stop()
	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := testCloud(t, "google")
	c.live, err = c.googleStream(t.Context(), pb.NewSpeechClient(conn))
	if err != nil {
		t.Fatal(err)
	}
	c.live.close = func() {}
	checkStreaming(t, c)
}
func checkStreaming(t *testing.T, c *cloudSession) {
	pcm := make([]byte, 4096)
	deadline := time.Now().Add(3 * time.Second)
	for {
		text, err := c.push(pcm, false)
		if err != nil {
			t.Fatal(err)
		}
		if text == "hello" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no interim caption")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if text, err := c.push(pcm, true); err != nil || text != "hello there" {
		t.Fatal(text, err)
	}
}
func TestAzureStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Ocp-Apim-Subscription-Key") != testKey {
			t.Error("missing credential")
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, config, err := ws.Read(ctx)
		if err != nil || !bytes.Contains(config, []byte("speech.config")) {
			t.Error("missing config")
			return
		}
		send := func(path, body string) { ws.Write(ctx, websocket.MessageText, []byte("Path:"+path+"\r\n\r\n"+body)) }
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			audio := data[2+int(binary.BigEndian.Uint16(data)):]
			if len(audio) == 0 {
				send("speech.phrase", `{"RecognitionStatus":"Success","DisplayText":"hello there (click)"}`)
				send("turn.end", "")
				return
			}
			if !bytes.HasPrefix(audio, []byte("RIFF")) {
				send("speech.hypothesis", `{"Text":"hello"}`)
			}
		}
	}))
	defer srv.Close()
	c := testCloud(t, "azure")
	c.endpoint = "ws" + strings.TrimPrefix(srv.URL, "http")
	checkStreaming(t, c)
}
