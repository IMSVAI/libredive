package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
)

type timeline struct {
	refresh        bool
	room           app.Instance
	tools          map[string]app.Event
	mcpCalls       map[string]bool
	speaker, group string
}

func str(o object, key string) string   { v, _ := o[key].(string); return v }
func child(o object, key string) object { v, _ := o[key].(object); return v }
func textOf(data any) (string, string) {
	var text strings.Builder
	var image string
	var walk func(any)
	walk = func(raw any) {
		switch v := raw.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case object:
			if str(v, "type") == "image" {
				image = "data:" + str(v, "mimeType") + ";base64," + str(v, "data")
				return
			}
			text.WriteString(str(v, "text"))
			if v["type"] == "resource" {
				text.WriteString(str(child(v, "resource"), "uri"))
			}
			walk(v["content"])
		case string:
			text.WriteString(v)
		}
	}
	walk(data)
	return text.String(), image
}
func (t *timeline) convert(ev paddock.Event) (app.Event, error) {
	var msg struct {
		Method string
		ID     json.RawMessage
		Params object
	}
	if err := json.Unmarshal(ev.Payload, &msg); err != nil {
		return app.Event{}, err
	}
	t.refresh = msg.Method == "paddock/config" || str(child(msg.Params, "update"), "sessionUpdate") == "current_mode_update"
	p := msg.Params
	e := app.Event{Sequence: ev.Sequence}
	id := fmt.Sprint(ev.Sequence)
	switch msg.Method {
	case "paddock/queue":
		if p["action"] != "enqueued" {
			return e, nil
		}
		e.Type = "user"
		e.ID = str(p, "turnId")
		e.Text, e.Image = textOf(child(p, "params")["prompt"])
		t.speaker = ""
	case "paddock/turn", "paddock/process", "paddock/auto-approve", "paddock/config":
		t.speaker = ""
		if msg.Method == "paddock/turn" {
			t.room.State = state(str(p, "state"))
			if p["state"] == "failed" {
				e.Text = str(p, "message")
			}
		}
		if msg.Method == "paddock/process" && p["state"] == "exited" {
			t.room.State = "stopped"
		}
		if enabled, ok := p["enabled"].(bool); ok {
			t.room.AutoApprove = enabled
		}
		e.Type = "state"
	case "paddock/request":
		if p["state"] == "answered" {
			e.Type = "permission_resolved"
			e.RequestID = p["id"]
		}
	case "session/request_permission":
		e.Type = "permission"
		e.ID = string(msg.ID)
		e.RequestID = msg.ID
		e.Options = p["options"]
		call := child(p, "toolCall")
		e.Title = strings.TrimSpace(str(call, "title"))
		if e.Title == "" {
			e.Title = t.tools[str(call, "toolCallId")].Title
		}
		if e.Title == "" {
			e.Title = str(child(call, "rawInput"), "command")
		}
		if e.Title == "" {
			e.Title = "Permission requested for " + t.room.Image
		}
	case "session/update":
		u := child(p, "update")
		switch str(u, "sessionUpdate") {
		case "agent_message_chunk", "user_message_chunk":
			e.Type = "delta"
			if u["sessionUpdate"] == "user_message_chunk" {
				e.Type = "user"
			}
			if t.speaker != e.Type {
				t.speaker = e.Type
				t.group = id
			}
			e.ID = str(u, "messageId")
			if e.ID == "" {
				e.ID = t.group
			}
			e.Text, e.Image = textOf(u["content"])
		case "tool_call", "tool_call_update":
			t.speaker = ""
			key := str(u, "toolCallId")
			e = t.tools[key]
			e.Sequence = ev.Sequence
			e.Type = "tool"
			e.ID = key
			if v := str(u, "title"); v != "" {
				e.Title = v
			}
			if v := str(u, "kind"); v != "" {
				e.Kind = v
			}
			if v := str(u, "status"); v != "" {
				e.Status = v
			}
			if e.Status == "" {
				e.Status = "pending"
			}
			if detail, img := textOf(u["content"]); detail != "" || img != "" {
				e.Details = detail
				e.Image = img
			} else if raw := u["rawInput"]; raw != nil {
				data, _ := json.MarshalIndent(raw, "", "  ")
				e.Details = string(data)
			}
			t.toolActivity(&e, u)
			t.tools[key] = e
		case "current_mode_update":
			e.Type = "state"
		case "config_option_update":
			t.room.ConfigOptions = u["configOptions"]
			e.Type = "state"
		case "session_info_update":
			if title := chatTitle(str(u, "title")); !t.room.Channel && title != "" {
				t.room.Title = title
				e.Type = "state"
			}
		}
	}
	// Hide internal wake prompts in both live queue events and replay.
	if e.Type == "user" {
		if strings.HasPrefix(e.Text, helperMarker) {
			return app.Event{Sequence: ev.Sequence}, nil
		}
		if strings.HasPrefix(e.Text, "[STT] ") {
			e.Text = strings.TrimSuffix(e.Text, voiceReminder)
			// Older voice prompts also included a generated instruction on the last line.
			if i := strings.LastIndex(e.Text, "\n[Voice mode: use Libredive "); i >= 0 && strings.HasSuffix(e.Text, "Keep the final reply brief.]") {
				e.Text = e.Text[:i]
			}
		}
		if t.room.Name == generalName && (e.Text == firstWake(0) || e.Text == firstWake(0x412)) ||
			!t.room.Channel && (e.Text == chatWake(0) || e.Text == chatWake(0x412)) {
			return app.Event{Sequence: ev.Sequence}, nil
		}
	}
	if e.Type == "state" {
		snapshot := t.room
		e.Instance = &snapshot
	}
	return e, nil
}
func (b *Backend) Events(ctx context.Context, name string, since int64, emit func(app.Event) error) error {
	room, ok := b.room(name)
	if !ok {
		return errors.New("unknown instance")
	}
	initial, err := b.client.State(ctx, name)
	if err != nil {
		return err
	}
	t := timeline{room: room, tools: map[string]app.Event{}}
	// Rebuild partial tool cards and chunk grouping on reconnect without re-emitting old rows.
	return b.client.Events(ctx, name, 0, true, func(ev paddock.Event) error {
		e, err := t.convert(ev)
		if err != nil {
			return err
		}
		if e.Type == "" || e.Sequence <= since {
			return nil
		}
		e.Replay = e.Sequence <= initial.LastSequence
		if !room.Channel && !e.Replay && (e.Type == "user" || e.Type == "delta") {
			b.mu.Lock()
			cur, ok := b.rooms[name]
			if !ok || cur.SessionID != room.SessionID || cur.Image != room.Image {
				b.mu.Unlock()
				return context.Canceled
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			if later(now, cur.UpdatedAt) {
				cur.UpdatedAt = now
				b.rooms[name] = cur
			}
			t.room.UpdatedAt = cur.UpdatedAt
			b.mu.Unlock()
		}
		if e.Type == "permission_resolved" {
			if e.Replay {
				return nil
			}
			b.mu.Lock()
			delete(b.approvals, name+"/"+requestKey(e.RequestID))
			b.mu.Unlock()
		}
		if e.Type == "permission" && e.Replay && !pending(initial, e.RequestID) {
			return nil
		}
		if e.Type == "permission" {
			b.trackApproval(name, e)
		}
		if e.Type == "state" {
			if e.Replay {
				e.Instance.State = state(initial.Turn)
				e.Instance.AutoApprove = initial.AutoApprove
				e.Instance.ConfigOptions = options(initial.ConfigOptions, initial.Modes)
			} else if t.refresh {
				if snap, err := b.client.State(ctx, name); err == nil {
					e.Instance.ConfigOptions = options(snap.ConfigOptions, snap.Modes)
					e.Instance.AutoApprove = snap.AutoApprove
				}
			}
			if now, ok := b.room(name); ok && now.SessionID != room.SessionID {
				return context.Canceled
			}
			if e.Text != "" {
				e.Instance.Preview = e.Text
			}
			t.room = b.remember(*e.Instance)
			e.Instance.UpdatedAt = t.room.UpdatedAt
		}
		return emit(e)
	})
}
