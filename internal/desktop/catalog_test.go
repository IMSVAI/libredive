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
			fmt.Fprint(w, `[{"name":"chat-a","sessionId":"s","image":"claude","turn":"running","createdAt":"2026-12-10T00:00:00Z"}]`)
		case "/v1/sessions":
			if r.URL.Query().Get("cwd") != dir {
				t.Error("wrong cwd")
			}
			fmt.Fprint(w, `[{"image":"claude","sessionId":"s","title":"일상적인 인사"},{"image":"codex","sessionId":"s","title":"other"}]`)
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
	if err != nil || len(first.Sessions) != 1 || first.Sessions[0].Title != "일상적인 인사" || first.Sessions[0].Name != "chat-a" || first.Next != "1" {
		t.Fatal(first, err)
	}
	page, err := b.List(ctx, first.Next, 1)
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].Image != "codex" || page.Next != "" {
		t.Fatal(page, err)
	}
	room, err := b.Do(ctx, "", "load", app.Request{Image: "claude", SessionID: "s"})
	if err != nil || room.Name != "chat-a" || room.Title != "일상적인 인사" {
		t.Fatal(room, err)
	}
}
