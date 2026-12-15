package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBoundary(t *testing.T) {
	h := handler("127.0.0.1:1234", "secret", newMock())
	for _, tc := range []struct {
		path, token, origin string
		code                int
	}{
		{"/api/settings/agent-logins", "", "", 401},
		{"/api/settings/agent-logins", "secret", "https://example.org", 403},
		{"/api/settings/agent-logins", "secret", "", 200},
		{"/", "", "", 200}, {"/api/sessions", "", "", 401}, {"/api/sessions", "secret", "https://example.org", 403}, {"/api/sessions", "secret", "", 200},
	} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:1234"+tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:1234/api/instances/room-1/turns/cancel", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"idle"`) {
		t.Fatal(w.Body.String())
	}
}
func TestReplay(t *testing.T) {
	m := newMock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := m.List(ctx, "", 20)
	if len(c.Sessions) != 20 || c.Next == "" {
		t.Fatal("missing next page")
	}
	n := int64(2)
	m.Events(ctx, c.Channels[0].Name, n, func(e Event) error {
		n++
		if e.Sequence != n {
			t.Fatal(e)
		}
		cancel()
		return context.Canceled
	})
	if n != 3 {
		t.Fatal(n)
	}
}
