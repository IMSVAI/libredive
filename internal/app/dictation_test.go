package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type dictationFixture struct{ *mock }

func (f dictationFixture) RegisterDictationRoutes(m *http.ServeMux) {
	f.mock.RegisterDictationRoutes(m)
	m.HandleFunc("GET /api/dictation/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-WebSocket-Protocol") != "dictation" {
			http.Error(w, "credential forwarded", 500)
			return
		}
		w.WriteHeader(204)
	})
}
func TestDictationBoundary(t *testing.T) {
	t.Setenv("LIBREDIVE_STATE", t.TempDir())
	const host = "127.0.0.1:1234"
	const origin = "http://" + host
	h := handler(host, "secret", dictationFixture{newMock()})
	for _, tc := range []struct {
		origin, protocol string
		code             int
	}{
		{"", "dictation, bearer.secret", 401}, {"https://example.org", "dictation, bearer.secret", 403},
		{origin, "dictation, bearer.invalid", 401}, {origin, "dictation, bearer.secret", 204},
	} {
		r := httptest.NewRequest("GET", origin+"/api/dictation/ws", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Sec-WebSocket-Protocol", tc.protocol)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
}
func TestWhisperModels(t *testing.T) {
	mux := http.NewServeMux()
	now := time.Now()
	newMock().registerMockDictation(mux, func() time.Time { return now })
	const path = "/api/settings/whisper/models"
	call := func(method, route string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, route, nil))
		if w.Code != status {
			t.Fatal(route, w.Code)
		}
		return w.Body.String()
	}
	call("POST", path+"/small/select", 409)
	call("POST", path+"/small/download", 204)
	now = now.Add(time.Second)
	if !strings.Contains(call("GET", path, 200), `"downloading":true`) {
		t.Fatal("missing progress")
	}
	now = now.Add(4 * time.Second)
	call("GET", path, 200)
	call("POST", path+"/small/select", 204)
	if !strings.Contains(call("GET", path, 200), `"active":"small"`) {
		t.Fatal("missing selection")
	}
	call("DELETE", path+"/small", 204)
	if !strings.Contains(call("GET", "/api/dictation", 200), `"available":false`) {
		t.Fatal("still active")
	}
	var r Request
	if json.Unmarshal([]byte(`{"stt":true}`), &r) != nil || !r.STT {
		t.Fatal("STT flag lost")
	}
}

func TestMockSpeechProvider(t *testing.T) {
	mux := http.NewServeMux()
	newMock().RegisterDictationRoutes(mux)
	for _, tc := range []struct {
		body, provider string
		configured     bool
		code           int
	}{
		{"", "local", false, 200},
		{`{"provider":"openai-realtime"}`, "", false, 400},
		{`{"provider":"openai-realtime","apiKey":"synthetic"}`, "openai-realtime", true, 200},
		{"", "openai-realtime", true, 200},
		{`{"provider":"local"}`, "local", true, 200},
		{`{"provider":"openai-realtime"}`, "openai-realtime", true, 200},
		{`{"provider":"openai-realtime","clearKey":true}`, "local", false, 200},
		{"", "local", false, 200},
	} {
		method := "POST"
		if tc.body == "" {
			method = "GET"
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/settings/whisper/provider", strings.NewReader(tc.body)))
		if w.Code != tc.code || strings.Contains(w.Body.String(), "synthetic") {
			t.Fatal("unexpected status or key disclosure", w.Code)
		}
		if tc.code == 200 {
			var got map[string]any
			if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 2 || got["provider"] != tc.provider || got["configured"] != tc.configured {
				t.Fatal("invalid provider status")
			}
		}
	}
}
