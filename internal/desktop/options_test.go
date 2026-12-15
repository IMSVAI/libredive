package desktop

import (
	"encoding/json"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"testing"
)

func TestModeFallback(t *testing.T) {
	result := options(nil, json.RawMessage(`{"currentModeId":"default","availableModes":[{"id":"default","name":"Ask"}]}`)).([]object)
	if len(result) != 1 || result[0]["currentValue"] != "default" {
		t.Fatal(result)
	}
}
func TestPendingIDs(t *testing.T) {
	s := paddock.Snapshot{PendingRequests: []json.RawMessage{json.RawMessage(`{"id":"42"}`)}}
	if !pending(s, json.RawMessage("42")) || !pending(s, json.RawMessage(`"42"`)) || pending(s, json.RawMessage("41")) {
		t.Fatal("wrong permission shown")
	}
}
func TestEvents(t *testing.T) {
	tl := timeline{tools: make(map[string]app.Event)}
	convert := func(n int64, s string) app.Event {
		e, err := tl.convert(paddock.Event{Sequence: n, Payload: json.RawMessage(s)})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	p := convert(1, `{"id":4,"method":"session/request_permission","params":{"toolCall":{"title":"click"},"options":[{"name":"Allow once","optionId":"yes"}]}}`)
	if p.Type != "permission" || p.Title != "click" || string(p.RequestID.(json.RawMessage)) != "4" {
		t.Fatal(p)
	}
	chunk := `{"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"x"}}}}`
	first := convert(2, chunk)
	second := convert(3, chunk)
	if first.ID != second.ID || first.Type != "delta" || second.Text != "x" {
		t.Fatal(first, second)
	}
	fail := convert(4, `{"method":"paddock/turn","params":{"state":"failed","message":"sign in"}}`)
	if fail.Type != "state" || fail.Text != "sign in" || fail.Instance.State != "idle" {
		t.Fatal(fail)
	}
}
