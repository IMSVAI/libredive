package mcp

import (
	"encoding/json"
	"image"
	"strings"
	"testing"
)

func TestRPC(t *testing.T) {
	input := `{"jsonrpc":"2.0","method":"initialize","id":"a","params":{"protocolVersion":"2025-03-26"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"click","arguments":{"x":3}}}
{"jsonrpc":"2.0","method":"tools/call","id":4,"params":{"name":"drag","arguments":{"from":{"x":1},"to":{}}}}
bad`
	var out strings.Builder
	if err := Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatal(len(lines))
	}
	for i, s := range lines {
		var r struct {
			Result struct {
				Tools           []object
				ProtocolVersion string
			}
			Error struct{ Code int }
		}
		if json.Unmarshal([]byte(s), &r) != nil || i == 0 && r.Result.ProtocolVersion != "2025-03-26" || i == 1 && len(r.Result.Tools) != 10 || i >= 2 && i < 4 && r.Error.Code != -32602 || i == 4 && r.Error.Code != -32700 {
			t.Fatal(s)
		}
	}
}
func TestScale(t *testing.T) {
	x, y, e := point(object{"x": float64(640), "y": float64(360)}, 2560, 1440)
	if x != 1280 || y != 720 || e != nil {
		t.Fatal(x, y, e)
	}
	if _, _, e = point(object{"x": float64(900), "y": float64(360)}, 1080, 1920); e == nil {
		t.Fatal("out of bounds")
	}
	for _, format := range []string{"png", "jpeg"} {
		r, e := screenshot(image.NewRGBA(image.Rect(0, 0, 10, 10)), format)
		if e != nil || r[1]["mimeType"] != "image/"+format {
			t.Fatal(e)
		}
	}
}
