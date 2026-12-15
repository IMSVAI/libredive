package whisper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "whisper-probe" {
		if ProbeVulkan() != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) == 3 && os.Args[1] == "whisper-worker" {
		if Worker(os.Args[2], os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}
func TestStore(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	payload := []byte("model")
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(payload) }))
	defer h.Close()
	s.url = h.URL + "/"
	m := s.find("tiny")
	m.SizeBytes = int64(len(payload))
	if s.Download(t.Context(), "tiny", nil) == nil || s.installed(m) {
		t.Fatal("corrupt data accepted")
	}
	m.digest = fmt.Sprintf("%x", sha256.Sum256(payload))
	if err := s.Download(t.Context(), "tiny", nil); err != nil {
		t.Fatal(err)
	}
	if s.Select("../tiny") == nil || s.Select("tiny") != nil || s.List().Active != "tiny" {
		t.Fatal(s.List())
	}
	if err := s.Delete("tiny"); err != nil || s.List().Active != "" || s.installed(m) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		h    specs
		want string
	}{{specs{}, "tiny"}, {specs{8 * gib, 0, 4, false}, "base"}, {specs{16 * gib, 8 * gib, 8, false}, "base"}, {specs{16 * gib, 8 * gib, 8, true}, "small"}} {
		if id, _ := recommend(tc.h); id != tc.want {
			t.Fatal(id)
		}
	}
}
func TestAgreementAndEndpoint(t *testing.T) {
	a := agreement{}
	a.update("하나 둘", 5000)
	a.update("하나 셋", 6000)
	if strings.Join(a.committed, " ") != "하나" || a.settled {
		t.Fatal(a)
	}
	a.update("하나 셋", 7000)
	if !a.settled {
		t.Fatal(a)
	}
	var events []frame
	st := stream{emit: func(f frame) error { events = append(events, f); return nil }, decode: func([]byte) (string, error) { return "hello", nil }}
	voice := make([]byte, 32000)
	for i := 0; i < len(voice); i += 2 {
		binary.LittleEndian.PutUint16(voice[i:], 4096)
	}
	for range 2 {
		for _, chunk := range [][]byte{make([]byte, 16000), voice, make([]byte, 24000)} {
			if err := st.feed(chunk); err != nil {
				t.Fatal(err)
			}
		}
	}
	st.feed(voice)
	st.finish("flush")
	if len(events) != 6 {
		t.Fatal(events)
	}
	for i, reason := range []string{"pause", "pause", "flush"} {
		if events[i*2]["type"] != "speech.start" || events[i*2+1]["reason"] != reason || events[i*2+1]["utteranceId"] != i+1 {
			t.Fatal(events)
		}
	}
}
func TestLiveSocket(t *testing.T) {
	dir := os.Getenv("LIBREDIVE_WHISPER_FIXTURE")
	if dir == "" {
		t.Skip("run with staged tiny model and jfk.wav")
	}
	s := New(dir)
	if err := s.Select("tiny"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(t.Context(), mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/dictation/ws", &websocket.DialOptions{Subprotocols: []string{"dictation"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if c.Subprotocol() != "dictation" {
		t.Fatal("missing protocol")
	}
	read := func() frame {
		var f frame
		if err := wsjson.Read(ctx, c, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := read()
	if f["type"] == "preparing" {
		f = read()
	}
	if f["type"] != "ready" {
		t.Fatal(f)
	}
	wav, err := os.ReadFile(filepath.Join(dir, "jfk.wav"))
	if err != nil {
		t.Fatal(err)
	}
	pcm := wav[bytes.Index(wav, []byte("data"))+8:]
	// Trim fixture silence so the second utterance ends by explicit flush.
	for len(pcm) >= 2 {
		x := int16(binary.LittleEndian.Uint16(pcm[len(pcm)-2:]))
		if x > 256 || x < -256 {
			break
		}
		pcm = pcm[:len(pcm)-2]
	}
	for i, reason := range []string{"pause", "flush"} {
		data := append(make([]byte, 16000), pcm[:min(len(pcm), 150000)]...)
		if i == 0 {
			data = append(data, make([]byte, 24000)...)
		}
		for len(data) > 0 {
			n := min(256, len(data))
			if err := c.Write(ctx, websocket.MessageBinary, data[:n]); err != nil {
				t.Fatal(err)
			}
			data = data[n:]
		}
		if i == 1 {
			wsjson.Write(ctx, c, frame{"type": "flush"})
		}
		if f := read(); f["type"] != "speech.start" {
			t.Fatal(f)
		}
		for {
			f := read()
			if f["type"] == "partial" {
				continue
			}
			t.Log(f)
			if f["type"] != "final" || f["reason"] != reason || f["utteranceId"] != float64(i+1) || f["text"] == "" {
				t.Fatal(f)
			}
			break
		}
	}
	wsjson.Write(ctx, c, frame{"type": "stop"})
}
