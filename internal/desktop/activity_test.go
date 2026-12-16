package desktop

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
)

func TestToolActivity(t *testing.T) {
	for _, tc := range []struct {
		input, kind, command string
		paths                []string
	}{
		{`{"title":"Bash","rawInput":{"command":"echo hello"}}`, "execute", "echo hello", nil},
		{`{"title":"Edit","rawInput":{"file_path":"C:/A B/test.txt","new_string":"private"}}`, "edit", "", []string{"C:/A B/test.txt"}},
		{`{"title":"Read","kind":"read","rawInput":{"file_path":"a"}}`, "read", "", nil},
		{`{"kind":"read","rawInput":{"command":["pwsh.exe","-NoProfile","-Command","Get-Content a"],"parsed_cmd":[]}}`, "execute", "Get-Content a", nil},
		{`{"kind":"edit","rawInput":{"changes":{"b":{},"a":{}}},"locations":[{"path":"a"}],"content":[{"type":"diff","path":"b"}]}`, "edit", "", []string{"a", "b"}},
		{`{"kind":"execute","title":"Run echo","rawInput":{"command":["echo","hello"]}}`, "execute", "echo hello", nil},
	} {
		tl := timeline{tools: map[string]app.Event{}}
		var u object
		if err := json.Unmarshal([]byte(tc.input), &u); err != nil {
			t.Fatal(err)
		}
		u["sessionUpdate"] = "tool_call"
		for i, status := range []string{"pending", "in_progress", "completed"} {
			if i > 0 {
				u = object{"sessionUpdate": "tool_call_update"}
			}
			u["status"] = status
			u["toolCallId"] = "abc"
			raw, _ := json.Marshal(object{"method": "session/update", "params": object{"update": u}})
			e, err := tl.convert(paddock.Event{Payload: raw})
			if err != nil || e.Type != "tool" || e.ID != "abc" || e.Status != status || e.Kind != tc.kind || e.Command != tc.command || !slices.Equal(e.Paths, tc.paths) {
				t.Fatal(tc.input, e, err)
			}
		}
	}
}

func TestActivityState(t *testing.T) {
	tl := timeline{}
	for _, s := range []string{"running", "cancelling", "failed", "running", "completed"} {
		raw, _ := json.Marshal(object{"method": "paddock/turn", "params": object{"state": s}})
		e, err := tl.convert(paddock.Event{Payload: raw})
		busy := s == "running" || s == "cancelling"
		if err != nil || e.Type != "state" || e.Instance == nil || (e.Instance.State == "running") != busy {
			t.Fatal(e, err)
		}
	}
}

func TestMCPActivityNeverOverlays(t *testing.T) {
	for _, u := range []object{
		{"title": "mcp__libredive__screenshot", "kind": "execute"},
		{"title": "mcp__libredive__click", "kind": "edit"},
		{"title": "Tool: libredive/clipboard_get", "kind": "execute"},
		{"title": "Run", "rawInput": object{"server": "another", "tool": "run", "command": "echo hidden"}},
		{"title": "mcp__other__write", "rawInput": object{"file_path": "a", "content": "hidden"}},
	} {
		tl := timeline{tools: map[string]app.Event{}}
		for i, v := range []object{u, {"title": "Bash", "kind": "execute", "rawInput": object{"command": "echo hidden"}}, {"kind": "edit", "locations": []object{{"path": "hidden"}}}} {
			v["sessionUpdate"] = "tool_call_update"
			if i == 0 {
				v["sessionUpdate"] = "tool_call"
			}
			v["toolCallId"] = "id"
			raw, _ := json.Marshal(object{"method": "session/update", "params": object{"update": v}})
			e, err := tl.convert(paddock.Event{Payload: raw})
			if err != nil || e.Kind != "other" || e.Command != "" || len(e.Paths) > 0 {
				t.Fatal(e, err)
			}
		}
	}
}
