package mcp

import (
	"github.com/IMSVAI/libredive/internal/overlay"
	"strings"
	"sync"
	"testing"
)

func TestPointerNotifications(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LIBREDIVE_STATE", dir)
	var mu sync.Mutex
	var last overlay.Event
	stop, err := overlay.Listen(dir, func(ev overlay.Event) bool { mu.Lock(); defer mu.Unlock(); last = ev; return true })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var d desktop
	notify, finish := d.pointer(1920, 1080)
	for x := 0; x < 500; x++ {
		notify(x, 0, "move")
	}
	notify(500, 2, "click")
	finish()
	mu.Lock()
	defer mu.Unlock()
	if last != d.last || last.Action != "click" || last.X != 500 || last.Y != 2 {
		t.Fatal(last, d.last)
	}
}

func TestShowMessage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LIBREDIVE_STATE", dir)
	stop, err := overlay.Listen(dir, func(e overlay.Event) bool { return e.Action == "show_message" && e.Text == "hello" })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	d := desktop{}
	var spec object
	for _, tool := range tools() {
		if tool["name"] == "show_message" {
			spec = tool["inputSchema"].(object)
		}
	}
	if spec == nil {
		t.Fatal("missing tool schema")
	}
	for _, p := range []string{"top-left", "top-center", "top-right", "left-center", "center", "right-center", "bottom-left", "bottom-center", "bottom-right"} {
		if err := validate(spec, object{"text": "hello", "position": p}); err != nil {
			t.Fatal(p, err)
		}
		out, err := d.call("show_message", object{"text": "hello", "position": p})
		if err != nil || !strings.Contains(out[0]["text"].(string), p) {
			t.Fatal(p, err)
		}
	}
	for _, txt := range []string{"", strings.Repeat("가", 161), "unavailable"} {
		if _, err = d.call("show_message", object{"text": txt, "position": "top-left"}); err == nil {
			t.Fatal("accepted", txt)
		}
	}
	if d.c != nil {
		t.Fatal("opened VNC")
	}
}
