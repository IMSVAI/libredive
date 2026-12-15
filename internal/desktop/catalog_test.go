package desktop

import (
	"context"
	"crypto/rand"
	"fmt"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/Microsoft/go-winio"
	"net/http"
	"testing"
)

func TestCatalogLiveAndPaged(t *testing.T) {
	dir := t.TempDir()
	pipe := "libredive-test-" + rand.Text()
	ln, err := winio.ListenPipe(`\\.\pipe\`+pipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/instances":
			fmt.Fprint(w, `[{"name":"chat-a","sessionId":"s","image":"claude","turn":"running","createdAt":"2020-12-10T00:00:00Z"}]`)
		case "/v1/instances/chat-a/state":
			fmt.Fprint(w, `{"turn":"idle","lastSequence":1}`)
		case "/v1/instances/chat-a/events":
			fmt.Fprintln(w, `{"sequence":1,"payload":{"method":"session/update","params":{"update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"old"}}}}}`)
			fmt.Fprintln(w, `{"sequence":2,"payload":{"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"new"}}}}}`)
			fmt.Fprintln(w, `{"sequence":3,"payload":{"method":"paddock/turn","params":{"state":"idle"}}}`)
		case "/v1/instances/chat-a/turns":
			fmt.Fprint(w, `{"turn":"running"}`)
		case "/v1/sessions":
			if r.URL.Query().Get("cwd") != dir {
				t.Error("wrong cwd")
			}
			fmt.Fprint(w, `[{"image":"claude","sessionId":"s","title":"일상적인 인사","updatedAt":"2020-12-11T00:00:00Z"},{"image":"codex","sessionId":"s","title":"other","updatedAt":"2020-12-12T00:00:00Z"}]`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(400)
		}
	})}
	go server.Serve(ln)
	defer server.Close()
	c, err := paddock.New("npipe:////./pipe/"+pipe, dir, "test.exe", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := New(c, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, err := b.List(ctx, "", 1)
	if err != nil || len(first.Sessions) != 1 || first.Sessions[0].Image != "codex" || first.Next != "1" {
		t.Fatal(first, err)
	}
	page, err := b.List(ctx, first.Next, 1)
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].Name != "chat-a" || page.Next != "" {
		t.Fatal(page, err)
	}
	room, err := b.Do(ctx, "", "load", app.Request{Image: "claude", SessionID: "s"})
	if err != nil || room.Name != "chat-a" || room.Title != "일상적인 인사" {
		t.Fatal(room, err)
	}
	const prior = "2020-12-11T00:00:00Z"
	if room.UpdatedAt != prior {
		t.Fatal("lost provider activity", room)
	}

	var n int
	err = b.Events(ctx, room.Name, 0, func(e app.Event) error {
		n++
		cur, _ := b.room(room.Name)
		if e.Replay != (e.Sequence <= 1) {
			t.Fatal("wrong replay flag", e)
		}
		if e.Replay && cur.UpdatedAt != room.UpdatedAt {
			t.Fatal("replay promoted chat", cur)
		}
		if !e.Replay && !later(cur.UpdatedAt, room.UpdatedAt) {
			t.Fatal("live activity lost", cur)
		}
		if e.Instance != nil && e.Instance.UpdatedAt != cur.UpdatedAt {
			t.Fatal("stale snapshot", e.Instance)
		}
		return nil
	})
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	sent, err := b.Do(ctx, room.Name, "turns", app.Request{Text: "next"})
	if err != nil || !later(sent.UpdatedAt, room.UpdatedAt) {
		t.Fatal(sent, err)
	}
	refreshed, err := b.List(ctx, "", 1)
	if err != nil || len(refreshed.Sessions) != 1 || refreshed.Sessions[0].Name != "chat-a" || refreshed.Sessions[0].UpdatedAt != sent.UpdatedAt {
		t.Fatal("stale refresh", refreshed, err)
	}
}
