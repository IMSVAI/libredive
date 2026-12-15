package whisper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type testWarmDecoder struct {
	ctx    context.Context
	gate   chan struct{}
	closed chan struct{}
}

func (d *testWarmDecoder) transcribe([]byte) (string, error) {
	select {
	case <-d.gate:
		return "discard this", nil
	case <-d.ctx.Done():
		return "", d.ctx.Err()
	}
}
func (d *testWarmDecoder) close() { close(d.closed) }

func testWarmStore(t *testing.T) (*Store, chan *testWarmDecoder) {
	t.Helper()
	s := newStore(t.TempDir(), specs{})
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tiny", "small"} {
		m := s.find(id)
		m.SizeBytes = 1
		if err := os.WriteFile(s.path(m), []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	starts := make(chan *testWarmDecoder, 4)
	s.life = t.Context()
	s.idle = time.Minute
	s.startGPU = func(ctx context.Context, _ string, _ bool) (decoder, error) {
		d := &testWarmDecoder{ctx, make(chan struct{}), make(chan struct{})}
		starts <- d
		return d, nil
	}
	if err := s.Select("small"); err != nil {
		t.Fatal(err)
	}
	return s, starts
}

func waitClosed(t *testing.T, d *testWarmDecoder) {
	t.Helper()
	select {
	case <-d.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("worker leaked")
	}
}

func TestWarmReuseExpiryAndSwitch(t *testing.T) {
	s, starts := testWarmStore(t)
	d := <-starts
	if !s.preparing() {
		t.Fatal("missing preparation")
	}
	s.mu.Lock()
	p := s.checkoutLocked()
	s.idle = 50 * time.Millisecond
	s.mu.Unlock()
	close(d.gate)
	<-p.done
	s.release(p, "small")
	s.mu.Lock()
	q := s.checkoutLocked()
	s.mu.Unlock()
	if q != p || q.worker.current != d {
		t.Fatal("worker restarted")
	}
	select {
	case <-d.closed:
		t.Fatal("expired during session")
	case <-time.After(100 * time.Millisecond):
	}
	s.release(q, "small")
	waitClosed(t, d)
	s.mu.Lock()
	p = s.checkoutLocked()
	s.mu.Unlock()
	d = <-starts
	s.release(p, "small")
	waitClosed(t, d)
	if err := s.Select("tiny"); err != nil {
		t.Fatal(err)
	}
	d = <-starts
	if err := s.Select("small"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, d)
	d = <-starts
	if err := s.Delete("small"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, d)
}

func TestWarmSocket(t *testing.T) {
	s, starts := testWarmStore(t)
	d := <-starts
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.socket(ctx, w, r) }))
	defer srv.Close()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	for _, want := range []string{"preparing", "ready"} {
		var f frame
		if err := wsjson.Read(ctx, c, &f); err != nil || f["type"] != want {
			t.Fatal(f, err)
		}
		if want == "preparing" {
			close(d.gate)
		}
	}
	if err := wsjson.Write(ctx, c, frame{"type": "stop"}); err != nil {
		t.Fatal(err)
	}
	c.Read(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.warm == nil || s.warm.worker.current != d {
		t.Fatal("worker was not retained")
	}
	s.dropLocked()
	waitClosed(t, d)
}
