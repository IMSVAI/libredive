//go:build windows

package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/supervisor"
)

// The fixture runs inside Paddock as a local ACP agent. No screenshots or
// credentials leave the machine. Real desktop input is deliberately excluded.
func TestACPFixture(t *testing.T) {
	if os.Getenv("LIBREDIVE_FIXTURE") != "1" {
		t.Skip("ACP test subprocess")
	}
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	var server struct {
		Command string
		Args    []string
		Env     []struct{ Name, Value string }
	}
	for {
		var req struct {
			ID     any
			Method string
			Params struct {
				MCPServers []json.RawMessage
				Prompt     []object
			}
		}
		if dec.Decode(&req) != nil {
			return
		}
		result := object{}
		switch req.Method {
		case "initialize":
			result = object{"protocolVersion": 1, "agentCapabilities": object{"loadSession": true}}
		case "session/new", "session/load":
			if len(req.Params.MCPServers) != 1 || json.Unmarshal(req.Params.MCPServers[0], &server) != nil {
				os.Exit(2)
			}
			result = object{"sessionId": "test-session"}
		case "session/list":
			result = object{"sessions": []any{}}
		case "session/prompt":
			if len(req.Params.Prompt) != 1 || str(req.Params.Prompt[0], "text") != "capture" {
				os.Exit(3)
			}
			cmd := exec.Command(server.Command, server.Args...)
			cmd.Env = os.Environ()
			for _, v := range server.Env {
				cmd.Env = append(cmd.Env, v.Name+"="+v.Value)
			}
			cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","id":1,"params":{"name":"screenshot","arguments":{}}}` + "\n")
			raw, err := cmd.Output()
			var reply struct {
				Result struct {
					Content []object
					IsError bool
				}
			}
			if err != nil || json.Unmarshal(raw, &reply) != nil || reply.Result.IsError || len(reply.Result.Content) != 2 || str(reply.Result.Content[1], "mimeType") != "image/jpeg" {
				os.Exit(4)
			}
			for _, u := range []object{
				{"sessionUpdate": "tool_call", "toolCallId": "shot", "title": "screenshot", "kind": "read", "status": "pending"},
				{"sessionUpdate": "tool_call_update", "toolCallId": "shot", "status": "completed", "content": []object{{"type": "content", "content": reply.Result.Content[1]}}},
				{"sessionUpdate": "agent_message_chunk", "content": object{"type": "text", "text": "captured"}},
			} {
				enc.Encode(object{"jsonrpc": "2.0", "method": "session/update", "params": object{"sessionId": "test-session", "update": u}})
			}
			result = object{"stopReason": "end_turn"}
		}
		if req.ID != nil {
			enc.Encode(object{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}
	}
}

func TestDesktopTurn(t *testing.T) {
	exe := os.Getenv("LIBREDIVE_TEST_EXE")
	if exe == "" {
		t.Skip("set LIBREDIVE_TEST_EXE for a live local desktop capture")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	argv, _ := json.Marshal([]string{self, "-test.run=^TestACPFixture$"})
	t.Setenv("LIBREDIVE_FIXTURE", "1")
	t.Setenv("PADDOCK_IMAGE_CODEX_COMMAND", string(argv))
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	chats, e := ChatDir()
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	srv, err := supervisor.Start(ctx, filepath.Dir(exe), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c, err := paddock.New(srv.Endpoint, dir, exe, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := New(c, chats, dir)
	if err != nil {
		t.Fatal(err)
	}
	room, err := b.Do(ctx, "", "create", app.Request{Image: "codex", Channel: true, Name: "테스트"})
	if err != nil || !room.Channel || room.Title != "테스트" {
		t.Fatal(room, err)
	}
	if room.CWD != filepath.Join(dir, ".libredive", "channels", room.Title) {
		t.Fatal(room.CWD)
	}
	chat, e := b.Do(ctx, "", "create", app.Request{Image: "codex"})
	if e != nil || chat.CWD != chats {
		t.Fatal(chat.CWD, e)
	}
	if _, e = b.Do(ctx, chat.Name, "stop", app.Request{}); e != nil {
		t.Fatal(e)
	}
	if _, err = b.Do(ctx, room.Name, "turns", app.Request{Text: "capture"}); err != nil {
		t.Fatal(err)
	}
	done := errors.New("complete")
	var user, shot, answer bool
	err = b.Events(ctx, room.Name, 0, func(e app.Event) error {
		t.Log(e.Sequence, e.Type, e.Status)
		switch e.Type {
		case "user":
			user = e.Text == "capture"
		case "tool":
			shot = e.Status == "completed" && e.Title == "screenshot" && strings.HasPrefix(e.Image, "data:image/jpeg;base64,")
		case "delta":
			answer = e.Text == "captured"
		case "state":
			if e.Instance.State == "idle" && answer {
				return done
			}
		}
		return nil
	})
	if !errors.Is(err, done) || !user || !shot || !answer {
		t.Fatal(fmt.Sprintf("turn: user=%t screenshot=%t answer=%t err=%v", user, shot, answer, err))
	}
	if _, err = b.Do(ctx, room.Name, "stop", app.Request{}); err != nil {
		t.Fatal(err)
	}
	b, err = New(c, chats, dir)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := b.room(room.Name); !ok || r.State != "stopped" || r.SessionID != room.SessionID {
		t.Fatal("lost channel")
	}
	if _, err = b.Do(ctx, room.Name, "start", app.Request{}); err != nil {
		t.Fatal(err)
	}
}
