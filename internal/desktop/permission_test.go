package desktop

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/Microsoft/go-winio"
)

func TestVoicePermission(t *testing.T) {
	pipe := "libredive-" + rand.Text()
	ln, err := winio.ListenPipe(`\\.\pipe\`+pipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	answers := make(chan object, 2)
	srv := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/instances/chat/state":
			fmt.Fprint(w, `{"lastSequence":2,"pendingRequests":[{"id":"7"}],"turn":"running"}`)
		case "/v1/instances/chat/events":
			fmt.Fprintln(w, `{"sequence":1,"payload":{"id":6,"method":"session/request_permission"}}
{"sequence":2,"payload":{"id":7,"method":"session/request_permission","params":{"toolCall":{"rawInput":{"command":"dir"}},"options":[{"kind":"allow_once","optionId":"A"}]}}}
{"sequence":3,"payload":{"method":"paddock/request","params":{"state":"answered","id":"7"}}}`)
		case "/v1/instances/chat/exec":
			var a object
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
				t.Error(err)
			}
			answers <- a
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(400)
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()
	dir := t.TempDir()
	c, err := paddock.New("npipe:////./pipe/"+pipe, dir, "test.exe", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := New(c, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	b.remember(app.Instance{Name: "chat"})
	var got []app.Event
	err = b.Events(t.Context(), "chat", 0, func(e app.Event) error { got = append(got, e); return nil })
	if err != nil || len(got) != 2 || got[0].Title != "dir" || got[0].Options.([]any)[0].(object)["kind"] != "allow_once" || got[1].Type != "permission_resolved" || got[1].RequestID != "7" {
		t.Fatal(got, err)
	}
	for _, cancel := range []bool{false, true} {
		if _, err = b.Do(t.Context(), "chat", "permission", app.Request{RequestID: got[0].RequestID, OptionID: "A", Cancel: cancel}); err != nil {
			t.Fatal(err)
		}
		a := <-answers
		o := child(child(a, "result"), "outcome")
		if a["id"] != float64(7) || a["jsonrpc"] != "2.0" || cancel && (o["outcome"] != "cancelled" || o["optionId"] != nil) || !cancel && (o["outcome"] != "selected" || o["optionId"] != "A") {
			t.Fatal(a)
		}
	}
}
func TestVoiceReminderHidden(t *testing.T) {
	p, _ := prompt(app.Request{Text: "hello", STT: true})
	raw, _ := json.Marshal(object{"method": "paddock/queue", "params": object{"action": "enqueued", "params": object{"prompt": p}}})
	e, err := new(timeline).convert(paddock.Event{Payload: raw})
	if err != nil || e.Text != "[STT] hello" {
		t.Fatal(e, err)
	}
}
