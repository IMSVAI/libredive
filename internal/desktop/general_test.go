package desktop

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/IMSVAI/libredive/internal/agents"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/Microsoft/go-winio"
)

func TestGeneral(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	for rel, data := range map[string]string{"agents/opencode/current": "1.19.6-test", "agents/opencode/1.19.6-test/bin/opencode.exe": ""} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pipe := "libredive-test-" + rand.Text()
	ln, err := winio.ListenPipe(`\\.\pipe\`+pipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(dir, ".libredive", "channels", "general")
	var opens, turns, chatTurns atomic.Int32
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q object
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		switch r.URL.Path {
		case "/v1/managed-instances/load":
			json.NewEncoder(w).Encode(object{"payload": object{"method": "paddock/instance", "params": object{"name": q["name"], "image": "opencode", "sessionId": "older", "createdAt": "2026-12-10T12:00:00Z"}}})
		case "/v1/managed-instances":
			if name := str(q, "name"); strings.HasPrefix(name, "chat-") {
				json.NewEncoder(w).Encode(object{"name": name, "image": "opencode", "cwd": dir, "sessionId": "chat-session"})
				return
			}
			opens.Add(1)
			if q["name"] != generalName || q["image"] != "opencode" || q["cwd"] != cwd {
				t.Error("wrong channel")
			}
			json.NewEncoder(w).Encode(object{"name": generalName, "image": "opencode", "cwd": cwd, "sessionId": "test"})
		case "/v1/instances/" + generalName + "/turns":
			turns.Add(1)
			p, _ := textOf(child(q, "params")["prompt"])
			if p != firstWake(0x412) && p != firstWake(0x409) {
				t.Error(p)
			}
			fmt.Fprint(w, `{"turn":"running"}`)
		default:
			if strings.HasPrefix(r.URL.Path, "/v1/instances/chat-") && strings.HasSuffix(r.URL.Path, "/turns") {
				chatTurns.Add(1)
				p, _ := textOf(child(q, "params")["prompt"])
				if p != chatWake(0x412) && p != chatWake(0x409) {
					t.Error(p)
				}
				fmt.Fprint(w, `{"turn":"running"}`)
				return
			}
			t.Error(r.URL.Path)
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
	b.Agents = agents.New(dir)
	defer b.Agents.Close()
	for range 2 {
		r, err := b.EnsureGeneral(context.Background(), "claude")
		if err != nil || r.Title != "general" || r.CWD != cwd || r.State != "running" {
			t.Fatal(r, err)
		}
	}
	if _, err = os.Stat(filepath.Join(cwd, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	b, err = New(c, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := b.EnsureGeneral(context.Background(), ""); err != nil || r.Name != generalName {
		t.Fatal(r, err)
	}
	if err = os.WriteFile(filepath.Join(dir, "onboarding.complete"), []byte("done\n"), 0600); err != nil {
		t.Fatal(err)
	}
	delete(b.rooms, generalName)
	if err = b.save(); err != nil {
		t.Fatal(err)
	}
	if r, err := b.EnsureGeneral(context.Background(), ""); err != nil || r.Name != "" {
		t.Fatal(r, err)
	}
	chat, err := b.Do(t.Context(), "", "create", app.Request{Image: "opencode"})
	if err != nil || chat.State != "running" || chat.Channel {
		t.Fatal(chat, err)
	}
	loaded, err := b.Do(t.Context(), "", "load", app.Request{Image: "opencode", SessionID: chat.SessionID})
	if err != nil || loaded.Name != chat.Name || chatTurns.Load() != 1 {
		t.Fatal(loaded, err, chatTurns.Load())
	}
	const previous = "2024-01-01T12:00:00Z"
	b.history = []app.Instance{{Image: "opencode", SessionID: "older", UpdatedAt: previous}}
	older, err := b.Do(t.Context(), "", "load", app.Request{Image: "opencode", SessionID: "older"})
	if err != nil || older.UpdatedAt != previous || chatTurns.Load() != 1 {
		t.Fatal("history load promoted chat", older, err)
	}
	if opens.Load() != 1 || turns.Load() != 1 {
		t.Fatal("duplicate setup")
	}
}

func TestFirstWake(t *testing.T) {
	for lang, want := range map[uintptr]string{0x412: "Korean", 0x409: "English", 0x411: "English"} {
		greeting := chatWake(lang)
		if chatTitle(greeting[:75]) != "" || chatTitle("Voice conversation") != "Voice conversation" {
			t.Fatal("unexpected chat title")
		}
		for _, wantPart := range []string{"Write in " + want, "microphone button below the input", "voice conversation mode", "control the computer"} {
			if !strings.Contains(greeting, wantPart) {
				t.Fatal(greeting)
			}
		}
		tl := timeline{room: app.Instance{Name: "chat-a"}}
		raw, _ := json.Marshal(object{"method": "session/update", "params": object{"update": object{"sessionUpdate": "user_message_chunk", "content": object{"type": "text", "text": greeting}}}})
		if e, err := tl.convert(paddock.Event{Payload: raw, Sequence: 9}); err != nil || e.Type != "" || e.Text != "" || e.Sequence != 9 {
			t.Fatal(e, err)
		}
		p := firstWake(lang)
		if !strings.Contains(p, "Write in "+want) {
			t.Fatal(p)
		}
		for _, text := range []string{p, "hello"} {
			tl := timeline{room: app.Instance{Name: generalName}}
			raw, _ := json.Marshal(object{"method": "paddock/queue", "params": object{"action": "enqueued", "params": object{"prompt": []object{{"type": "text", "text": text}}}}})
			e, err := tl.convert(paddock.Event{Payload: raw, Sequence: 5})
			if err != nil || e.Sequence != 5 || (text == p && e.Type != "") || (text != "hello" && e.Text != "") || (text == "hello" && e.Text != text) {
				t.Fatal(e, err)
			}
		}
	}
}
